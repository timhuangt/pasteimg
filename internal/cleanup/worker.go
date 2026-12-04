package cleanup

import (
	"context"
	"log/slog"
	"time"

	"pasteimg/internal/db"
	"pasteimg/internal/storage"
)

// Worker periodically deletes expired image files and metadata records.
type Worker struct {
	repo      *db.Repository
	store     storage.Storage
	interval  time.Duration
	batchSize int
	logger    *slog.Logger
	nowFn     func() time.Time
}

// NewWorker creates a cleanup Worker.
func NewWorker(repo *db.Repository, store storage.Storage, interval time.Duration, logger *slog.Logger) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		repo:      repo,
		store:     store,
		interval:  interval,
		batchSize: 100,
		logger:    logger,
		nowFn:     time.Now,
	}
}

// Run starts the cleanup loop and blocks until ctx is canceled.
func (w *Worker) Run(ctx context.Context) {
	w.runTick(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.runTick(ctx)
		}
	}
}

func (w *Worker) runTick(ctx context.Context) {
	removed, err := w.CleanOnce(ctx)
	if err != nil {
		w.logger.Error("cleanup cycle failed", "error", err)
		return
	}
	if removed > 0 {
		w.logger.Info("expired images cleaned up", "count", removed)
	}
}

// CleanOnce deletes all images expired as of now in batches.
func (w *Worker) CleanOnce(ctx context.Context) (int, error) {
	total := 0
	now := w.nowFn()

	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}

		expired, err := w.repo.ListExpired(ctx, now, w.batchSize)
		if err != nil {
			return total, err
		}
		if len(expired) == 0 {
			return total, nil
		}

		batchRemoved := 0
		for _, rec := range expired {
			if err := w.store.Delete(ctx, rec.StorageKey); err != nil {
				w.logger.Warn("failed to delete expired file", "id", rec.ID, "key", rec.StorageKey, "error", err)
				continue
			}
			if rec.ThumbKey != "" {
				if err := w.store.Delete(ctx, rec.ThumbKey); err != nil {
					w.logger.Warn("failed to delete expired thumbnail", "id", rec.ID, "key", rec.ThumbKey, "error", err)
				}
			}
			if err := w.repo.DeleteByID(ctx, rec.ID); err != nil {
				w.logger.Warn("failed to delete expired record", "id", rec.ID, "error", err)
				continue
			}
			total++
			batchRemoved++
		}

		if len(expired) < w.batchSize || batchRemoved == 0 {
			break
		}
	}

	if _, err := w.repo.DeleteExpiredAlbums(ctx, now); err != nil {
		w.logger.Warn("failed to delete expired albums", "error", err)
	}
	return total, nil
}
