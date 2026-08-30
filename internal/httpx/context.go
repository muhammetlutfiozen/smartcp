package httpx

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/smartcp/smartcp/internal/logger"
)

type contextKey string

const (
	// TraceIDKey identifies the per-request correlation id in the context.
	TraceIDKey contextKey = "trace_id"
	// ActorKey identifies the authenticated principal in the context.
	ActorKey contextKey = "actor"
)

// WithTraceID stores the request correlation id.
func WithTraceID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, TraceIDKey, id)
}

// TraceIDFrom returns the request correlation id, or "" when unset.
func TraceIDFrom(ctx context.Context) string {
	if v, ok := ctx.Value(TraceIDKey).(string); ok {
		return v
	}
	return ""
}

// LogError records a server side failure with request context attached.
func LogError(r *http.Request, err error) {
	logger.FromContext(r.Context()).Error("request failed",
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.String("trace_id", TraceIDFrom(r.Context())),
		slog.String("error", err.Error()),
	)
}

// ClientIP resolves the caller address, honouring proxy headers when the
// direct peer is one of the configured trusted proxies.
func ClientIP(r *http.Request, trustedProxies []string) string {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	if !isTrusted(remote, trustedProxies) {
		return remote
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
		return xr
	}
	return remote
}

func isTrusted(ip string, trusted []string) bool {
	if len(trusted) == 0 {
		return false
	}
	parsed := net.ParseIP(ip)
	for _, t := range trusted {
		if t == "*" {
			return true
		}
		if strings.Contains(t, "/") {
			if _, cidr, err := net.ParseCIDR(t); err == nil && parsed != nil && cidr.Contains(parsed) {
				return true
			}
			continue
		}
		if t == ip {
			return true
		}
	}
	return false
}
