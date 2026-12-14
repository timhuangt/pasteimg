package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pasteimg/internal/cleanup"
	"pasteimg/internal/config"
	"pasteimg/internal/db"
	"pasteimg/internal/handler"
	"pasteimg/internal/middleware"
	"pasteimg/internal/storage"
	"pasteimg/internal/version"
	"pasteimg/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	cfg := config.Load()

	conn, err := db.Open(cfg.DBPath())
	if err != nil {
		logger.Error("failed to initialize database", "error", err)
		os.Exit(1)
	}
	defer conn.Close()

	repo := db.NewRepository(conn)

	store, err := storage.NewLocalStorage(cfg.UploadsDir())
	if err != nil {
		logger.Error("failed to initialize storage", "error", err)
		os.Exit(1)
	}

	templates, err := web.ParseTemplates()
	if err != nil {
		logger.Error("failed to parse templates", "error", err)
		os.Exit(1)
	}

	staticFS, err := web.StaticFS()
	if err != nil {
		logger.Error("failed to load static assets", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	limiter := middleware.NewRateLimiter(cfg.RateLimitPerMin, cfg.RateLimitBurst, cfg.TrustProxy, cfg.TrustedIPHeader)
	go limiter.StartEviction(ctx, 5*time.Minute, 15*time.Minute)

	cleaner := cleanup.NewWorker(repo, store, cfg.CleanupInterval, logger)
	go cleaner.Run(ctx)

	srvHandler := handler.NewServer(cfg, repo, store, limiter, templates, staticFS, logger)
	srvHandler.StartBackground(ctx)
	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srvHandler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("pasteimg server listening",
			"version", version.Version,
			"addr", cfg.Addr,
			"data_dir", cfg.DataDir,
			"default_ttl", cfg.DefaultTTL.String(),
			"max_ttl", cfg.MaxTTL.String(),
			"cleanup_interval", cfg.CleanupInterval.String(),
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}
