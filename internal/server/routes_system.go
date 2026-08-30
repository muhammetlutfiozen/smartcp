package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/middleware"
	"github.com/smartcp/smartcp/internal/services"
	"github.com/smartcp/smartcp/internal/tasks"
)

// mountCron exposes the automation control surface. Reads are available to
// staff with the automation permission; the trigger endpoints additionally
// accept an external caller holding the shared cron key.
func mountCron(api chi.Router, svc *services.Container, cfg *config.Config, scheduler *tasks.Scheduler) {
	if scheduler == nil {
		return
	}
	authn := middleware.NewAuthenticator(svc, cfg)

	api.Route("/cron", func(c chi.Router) {
		// External trigger: system cron or a monitoring service.
		c.Group(func(k chi.Router) {
			k.Use(middleware.CronKey(cfg.Cron.Key))
			k.Post("/run", func(w http.ResponseWriter, r *http.Request) {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
				defer cancel()
				httpx.OK(w, scheduler.RunAll(ctx))
			})
			k.Post("/run/{task}", func(w http.ResponseWriter, r *http.Request) {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
				defer cancel()
				result, err := scheduler.RunTask(ctx, handlers.Param(r, "task"))
				if err != nil {
					httpx.Error(w, r, httpx.BadRequest(err.Error()))
					return
				}
				httpx.OK(w, result)
			})
		})

		// Staff surface.
		c.Group(func(a chi.Router) {
			a.Use(authn.RequireAdmin())
			a.With(middleware.RequirePermission("settings.view")).
				Get("/status", func(w http.ResponseWriter, r *http.Request) {
					httpx.OK(w, scheduler.Status(r.Context()))
				})
			a.With(middleware.RequirePermission("settings.view")).
				Get("/history", func(w http.ResponseWriter, r *http.Request) {
					runs, err := scheduler.History(r.Context(), httpx.QueryInt(r, "limit", 100))
					if err != nil {
						httpx.Error(w, r, httpx.Internal(err))
						return
					}
					httpx.OK(w, runs)
				})
			a.With(middleware.RequirePermission("automation.run")).
				Post("/trigger/{task}", func(w http.ResponseWriter, r *http.Request) {
					result, err := scheduler.RunTask(r.Context(), handlers.Param(r, "task"))
					if err != nil {
						httpx.Error(w, r, httpx.BadRequest(err.Error()))
						return
					}
					httpx.OK(w, result)
				})
			a.With(middleware.RequirePermission("automation.run")).
				Post("/trigger", func(w http.ResponseWriter, r *http.Request) {
					httpx.OK(w, scheduler.RunAll(r.Context()))
				})
		})
	})
}

// mountFrontend serves the compiled single page application. Unknown paths
// fall through to index.html so client-side routing works on a hard refresh.
func mountFrontend(r chi.Router, cfg *config.Config) {
	root := cfg.HTTP.WebRoot
	index := filepath.Join(root, "index.html")

	if _, err := os.Stat(index); err != nil {
		// No build present: explain the situation instead of serving a 404.
		r.NotFound(func(w http.ResponseWriter, req *http.Request) {
			if strings.HasPrefix(req.URL.Path, "/api/") {
				httpx.Error(w, req, httpx.NotFound("Bilinmeyen uç nokta"))
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(placeholderPage))
		})
		return
	}

	fileServer := http.FileServer(http.Dir(root))
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") {
			httpx.Error(w, req, httpx.NotFound("Bilinmeyen uç nokta"))
			return
		}

		clean := filepath.Clean(req.URL.Path)
		target := filepath.Join(root, clean)
		// Guard against path traversal reaching outside the web root.
		if !strings.HasPrefix(target, filepath.Clean(root)) {
			http.NotFound(w, req)
			return
		}
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			// Hashed build assets are safe to cache for a long time.
			if strings.HasPrefix(clean, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, req)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, req, index)
	})
}

const placeholderPage = `<!doctype html>
<html lang="tr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Smart CP</title>
<style>
:root{color-scheme:light dark}
body{margin:0;min-height:100vh;display:grid;place-items:center;
 font:16px/1.6 ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;
 background:#F8FAFC;color:#1E293B}
@media (prefers-color-scheme:dark){body{background:#020617;color:#F8FAFC}}
.card{max-width:36rem;padding:2.5rem;text-align:center}
h1{font-size:1.75rem;margin:0 0 .5rem;letter-spacing:-.02em}
code{background:rgba(37,99,235,.12);color:#2563EB;padding:.2em .45em;border-radius:.35rem;
 font-family:ui-monospace,"JetBrains Mono",monospace;font-size:.9em}
p{color:#475569;margin:.75rem 0}
@media (prefers-color-scheme:dark){p{color:#94A3B8}}
</style></head>
<body><div class="card">
<h1>Smart CP API çalışıyor</h1>
<p>Arayüz derlenmemiş. Geliştirme için <code>cd web &amp;&amp; npm install &amp;&amp; npm run dev</code>,
üretim için <code>npm run build</code> komutunu çalıştırın.</p>
<p>API sağlık kontrolü: <code>/api/v1/health</code></p>
</div></body></html>`
