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
	"github.com/januarsyah901/pocong-patrol/internal/pipeline"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
	"github.com/januarsyah901/pocong-patrol/web"
)

func NewRouter(pool *pgxpool.Pool, logger *slog.Logger, cfg config.Config, client whatsapp.WhatsAppClient) http.Handler {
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
	queries := sqlc.New(pool)
	mountPublicRoutes(router, queries, media.UploadDirectory)
	notify := pipeline.StatusNotifier{Queries: queries, Client: client, ReplyKey: cfg.ReplyEncKey, Logger: logger}
	mountAdminRoutes(router, &adminAuth{queries: queries, secret: cfg.AdminJWTSecret}, adminHandler{queries: queries, db: pool, exportDB: pool, notify: notify.Send})
	router.Get("/admin", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, web.Files, "admin.html")
	})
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

func mountAdminRoutes(router chi.Router, auth *adminAuth, admin adminHandler) {
	router.Route("/api/admin", func(r chi.Router) {
		r.Post("/login", auth.login)
		r.Group(func(r chi.Router) {
			r.Use(auth.require)
			r.Post("/logout", auth.logout)
			r.Get("/issues", admin.issues)
			r.Get("/export.csv", admin.exportCSV)
			r.Get("/issues/{id}", admin.issue)
			r.Patch("/issues/{id}/status", admin.updateStatus)
		})
	})
}
