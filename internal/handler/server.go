package handler

import (
	"context"
	"encoding/json"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"pasteimg/internal/config"
	"pasteimg/internal/db"
	"pasteimg/internal/imageproc"
	"pasteimg/internal/middleware"
	"pasteimg/internal/storage"
)

// Server wires HTTP handlers, templates, and dependencies.
type Server struct {
	cfg           config.Config
	repo          *db.Repository
	store         storage.Storage
	validator     imageproc.Validator
	limiter       *middleware.RateLimiter
	deleteLimiter *middleware.RateLimiter
	decodeSem     chan struct{}
	templates     *template.Template
	staticFS      http.Handler
	logger        *slog.Logger
	nowFn         func() time.Time
}

// NewServer creates a new HTTP Server.
func NewServer(
	cfg config.Config,
	repo *db.Repository,
	store storage.Storage,
	limiter *middleware.RateLimiter,
	templates *template.Template,
	staticAssets fs.FS,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		cfg:   cfg,
		repo:  repo,
		store: store,
		validator: imageproc.Validator{
			MaxBytes:     cfg.MaxUploadBytes,
			MinDimension: cfg.MinDimension,
			MaxPixels:    cfg.MaxPixels,
		},
		limiter:       limiter,
		deleteLimiter: middleware.NewRateLimiter(30, 10, cfg.TrustProxy, cfg.TrustedIPHeader),
		decodeSem:     make(chan struct{}, 4),
		templates:     templates,
		staticFS:      http.FileServer(http.FS(staticAssets)),
		logger:        logger,
		nowFn:         time.Now,
	}
}

// StartBackground launches background maintenance tasks owned by Server.
func (s *Server) StartBackground(ctx context.Context) {
	go s.deleteLimiter.StartEviction(ctx, 5*time.Minute, 15*time.Minute)
}

// Routes returns the configured HTTP handler.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.Handle("GET /favicon.ico", s.staticFS)
	mux.Handle("GET /static/", http.StripPrefix("/static/", s.staticFS))
	mux.HandleFunc("POST /api/images", s.limiter.Wrap(s.handleUpload))
	mux.HandleFunc("DELETE /api/images/{id}", s.deleteLimiter.Wrap(s.handleDelete))
	mux.HandleFunc("POST /api/albums", s.limiter.Wrap(s.handleCreateAlbum))
	mux.HandleFunc("PATCH /api/albums/{id}", s.deleteLimiter.Wrap(s.handleUpdateAlbum))
	mux.HandleFunc("PATCH /api/albums/{id}/order", s.deleteLimiter.Wrap(s.handleReorderAlbum))
	mux.HandleFunc("DELETE /api/albums/{id}", s.deleteLimiter.Wrap(s.handleDeleteAlbum))
	mux.HandleFunc("DELETE /api/albums/{id}/images/{image_id}", s.deleteLimiter.Wrap(s.handleDeleteAlbumImage))
	mux.HandleFunc("GET /i/{id}", s.handleView)
	mux.HandleFunc("GET /a/{id}", s.handleViewAlbum)
	mux.HandleFunc("GET /raw/{filename}", s.handleRaw)
	mux.HandleFunc("GET /thumb/{filename}", s.handleThumb)
	mux.HandleFunc("GET /health", s.handleHealth)
	return middleware.SecurityHeaders(mux)
}

func (s *Server) baseURL(r *http.Request) string {
	if s.cfg.BaseURL != "" {
		return s.cfg.BaseURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	} else if s.cfg.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{
		"error":   code,
		"message": message,
	})
}
