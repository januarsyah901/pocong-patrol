package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/db"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/media"
	"github.com/januarsyah901/pocong-patrol/web"
)

func NewRouter(pool *pgxpool.Pool, logger *slog.Logger, cfg config.Config) http.Handler {
	router := chi.NewRouter()
	router.Use(withRequestID, logRequests(logger), recoverPanics(logger))
	webhook := webhookHandler{db: pool, cfg: cfg, logger: logger}
	router.Get("/webhook/whatsapp", webhook.verify)
	router.Post("/webhook/whatsapp", webhook.receive)
	router.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			WriteError(w, http.StatusServiceUnavailable, "NOT_READY", "Database unavailable")
			return
		}
		version, err := db.PostGISVersion(ctx, pool)
		if err != nil {
			WriteError(w, http.StatusServiceUnavailable, "NOT_READY", "PostGIS unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "postgis": version})
	})
	mountPublicRoutes(router, sqlc.New(pool), media.UploadDirectory)
	router.Get("/*", http.FileServer(http.FS(web.Files)).ServeHTTP)
	return router
}

func mountPublicRoutes(router chi.Router, queries *sqlc.Queries, uploadDirectory string) {
	public := publicHandler{queries: queries}
	router.Get("/api/issues", public.issues)
	router.Get("/api/issues/{id}", public.issue)
	router.Get("/api/heatmap", public.heatmap)
	router.Get("/api/stats", public.stats)
	router.Get("/uploads/{filename}", serveUpload(uploadDirectory))
	router.Get("/uploads/*", http.NotFound)
}
