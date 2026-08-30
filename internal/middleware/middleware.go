// Package middleware holds the HTTP middleware chain: request identity,
// logging, panic recovery, authentication, authorisation and rate limiting.
package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/logger"
	"github.com/smartcp/smartcp/internal/services"
)

// RequestID attaches a correlation id to every request and echoes it back.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = uuid.NewString()
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(httpx.WithTraceID(r.Context(), id)))
	})
}

// statusRecorder captures the response status for the access log.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Flush forwards flush calls, which streaming endpoints rely on.
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Logger writes one structured access log line per request and puts a
// request-scoped logger on the context.
func Logger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			traceID := httpx.TraceIDFrom(r.Context())

			reqLog := log.With(slog.String("trace_id", traceID))
			ctx := logger.WithContext(r.Context(), reqLog)

			rec := &statusRecorder{ResponseWriter: w, status: 0}
			next.ServeHTTP(rec, r.WithContext(ctx))

			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			// Health probes would otherwise dominate the log.
			if r.URL.Path == "/api/v1/health" && rec.status < 400 {
				return
			}

			attrs := []any{
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int("bytes", rec.bytes),
				slog.Duration("took", time.Since(started).Round(time.Millisecond)),
			}
			if actor := auth.FromRequest(r); actor != nil {
				attrs = append(attrs, slog.String("actor", string(actor.Scope)+":"+fmt.Sprint(actor.ID)))
			}
			switch {
			case rec.status >= 500:
				reqLog.Error("request", attrs...)
			case rec.status >= 400:
				reqLog.Warn("request", attrs...)
			default:
				reqLog.Info("request", attrs...)
			}
		})
	}
}

// Recover turns a panic into a 500 response instead of dropping the connection.
func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					// A broken pipe is the client hanging up, not a server fault.
					if err, ok := rec.(error); ok && strings.Contains(err.Error(), "broken pipe") {
						return
					}
					log.Error("panic recovered",
						slog.Any("panic", rec),
						slog.String("path", r.URL.Path),
						slog.String("trace_id", httpx.TraceIDFrom(r.Context())),
						slog.String("stack", string(debug.Stack())),
					)
					httpx.Error(w, r, httpx.Internal(fmt.Errorf("panic: %v", rec)))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders sets the baseline response hardening headers.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		if r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// Authenticator verifies bearer tokens and resolves the request principal.
type Authenticator struct {
	svc *services.Container
	cfg *config.Config
}

// NewAuthenticator builds the authentication middleware set.
func NewAuthenticator(svc *services.Container, cfg *config.Config) *Authenticator {
	return &Authenticator{svc: svc, cfg: cfg}
}

// bearerToken extracts the token from the Authorization header or a cookie.
func bearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if cookie, err := r.Cookie("scp_token"); err == nil {
		return cookie.Value
	}
	return ""
}

// require verifies a token of the expected scope and stores the principal.
func (a *Authenticator) require(scope auth.Scope) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			if token == "" {
				httpx.Error(w, r, httpx.Unauthorized("Oturum açmanız gerekiyor"))
				return
			}

			claims, err := a.svc.Tokens.ParseScoped(token, scope)
			if err != nil {
				httpx.Error(w, r, httpx.Unauthorized(err.Error()))
				return
			}

			ip := httpx.ClientIP(r, a.cfg.HTTP.TrustedProxies)
			actor, err := a.svc.Auth.ResolveActor(r.Context(), claims, ip)
			if err != nil {
				httpx.Error(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(), actor)))
		})
	}
}

// RequireClient gates the client area.
func (a *Authenticator) RequireClient() func(http.Handler) http.Handler {
	return a.require(auth.ScopeClient)
}

// RequireAdmin gates the admin area.
func (a *Authenticator) RequireAdmin() func(http.Handler) http.Handler {
	return a.require(auth.ScopeAdmin)
}

// Optional resolves a principal when a token is present but never rejects.
// It powers pages that render differently for signed-in visitors.
func (a *Authenticator) Optional() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			if token == "" {
				next.ServeHTTP(w, r)
				return
			}
			claims, err := a.svc.Tokens.Parse(token)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			ip := httpx.ClientIP(r, a.cfg.HTTP.TrustedProxies)
			actor, err := a.svc.Auth.ResolveActor(r.Context(), claims, ip)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(), actor)))
		})
	}
}

// RequirePermission gates a route behind one admin permission.
func RequirePermission(perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor := auth.FromRequest(r)
			if !actor.Can(perm) {
				httpx.Error(w, r, httpx.Forbidden("Bu işlem için yetkiniz yok: "+perm))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAnyPermission gates a route behind at least one of several permissions.
func RequireAnyPermission(perms ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor := auth.FromRequest(r)
			if !actor.CanAny(perms...) {
				httpx.Error(w, r, httpx.Forbidden("Bu işlem için yetkiniz yok"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimiter is a fixed-window per-IP limiter for sensitive endpoints.
type RateLimiter struct {
	mu       sync.Mutex
	counts   map[string]*window
	limit    int
	interval time.Duration
	proxies  []string
}

type window struct {
	count int
	reset time.Time
}

// NewRateLimiter builds a limiter allowing limit requests per interval per IP.
func NewRateLimiter(limit int, interval time.Duration, trustedProxies []string) *RateLimiter {
	rl := &RateLimiter{
		counts:   map[string]*window{},
		limit:    limit,
		interval: interval,
		proxies:  trustedProxies,
	}
	go rl.reap()
	return rl
}

// reap drops expired windows so the map cannot grow without bound.
func (rl *RateLimiter) reap() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		rl.mu.Lock()
		for key, w := range rl.counts {
			if now.After(w.reset) {
				delete(rl.counts, key)
			}
		}
		rl.mu.Unlock()
	}
}

// Middleware enforces the limit, keyed by client IP and route.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := httpx.ClientIP(r, rl.proxies) + "|" + r.URL.Path
		now := time.Now()

		rl.mu.Lock()
		entry, ok := rl.counts[key]
		if !ok || now.After(entry.reset) {
			entry = &window{count: 0, reset: now.Add(rl.interval)}
			rl.counts[key] = entry
		}
		entry.count++
		count, reset := entry.count, entry.reset
		rl.mu.Unlock()

		remaining := rl.limit - count
		if remaining < 0 {
			remaining = 0
		}
		w.Header().Set("X-RateLimit-Limit", fmt.Sprint(rl.limit))
		w.Header().Set("X-RateLimit-Remaining", fmt.Sprint(remaining))
		w.Header().Set("X-RateLimit-Reset", fmt.Sprint(reset.Unix()))

		if count > rl.limit {
			w.Header().Set("Retry-After", fmt.Sprint(int(time.Until(reset).Seconds())+1))
			httpx.Error(w, r, httpx.TooMany("Çok fazla istek gönderdiniz. Lütfen biraz bekleyin."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CronKey gates the HTTP cron trigger behind a shared secret.
func CronKey(expected string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if expected == "" {
				httpx.Error(w, r, httpx.Forbidden("CRON_KEY tanımlı değil; HTTP tetikleme kapalı"))
				return
			}
			supplied := r.Header.Get("X-Cron-Key")
			if supplied == "" {
				supplied = r.URL.Query().Get("key")
			}
			if !auth.SecureCompare(expected, supplied) {
				httpx.Error(w, r, httpx.Forbidden("Geçersiz cron anahtarı"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Timeout aborts a request that exceeds the given duration.
func Timeout(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
