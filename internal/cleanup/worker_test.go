package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pasteimg/internal/db"
	"pasteimg/internal/storage"
)

func TestWorker_CleanOnce(t *testing.T) {
	tmpDir := t.TempDir()
	conn, err := db.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	repo := db.NewRepository(conn)
	store, err := storage.NewLocalStorage(filepath.Join(tmpDir, "uploads"))
	if err != nil {
		t.Fatalf("new storage: %v", err)
	}

	ctx := context.Background()
	now := time.Now().UTC()

	expiredKey := store.KeyFor("exp12345", "png")
	if err := store.Save(ctx, expiredKey, []byte("expired-data")); err != nil {
		t.Fatalf("save expired: %v", err)
	}
	if err := repo.Create(ctx, db.ImageRecord{
		ID:              "exp12345",
		Ext:             "png",
		MimeType:        "image/png",
		SizeBytes:       12,
		Width:           10,
		Height:          10,
		StorageKey:      expiredKey,
		DeleteTokenHash: "hash1",
		CreatedAt:       now.Add(-48 * time.Hour),
		ExpiresAt:       now.Add(-1 * time.Hour),
	}); err != nil {
		t.Fatalf("create expired record: %v", err)
	}

	activeKey := store.KeyFor("act12345", "png")
	if err := store.Save(ctx, activeKey, []byte("active-data")); err != nil {
		t.Fatalf("save active: %v", err)
	}
	if err := repo.Create(ctx, db.ImageRecord{
		ID:              "act12345",
		Ext:             "png",
		MimeType:        "image/png",
		SizeBytes:       11,
		Width:           10,
		Height:          10,
		StorageKey:      activeKey,
		DeleteTokenHash: "hash2",
		CreatedAt:       now,
		ExpiresAt:       now.Add(24 * time.Hour),
	}); err != nil {
		t.Fatalf("create active record: %v", err)
	}

	worker := NewWorker(repo, store, time.Minute, nil)
	removed, err := worker.CleanOnce(ctx)
	if err != nil {
		t.Fatalf("clean once: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}

	if _, err := store.Open(ctx, expiredKey); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected expired file to be deleted, got %v", err)
	}
	rc, err := store.Open(ctx, activeKey)
	if err != nil {
		t.Fatalf("expected active file to remain, got %v", err)
	}
	_ = rc.Close()

	if _, err := repo.GetActiveByID(ctx, "act12345", now); err != nil {
		t.Fatalf("expected active record to remain, got %v", err)
	}
}

func TestWorker_CleanOnce_ExpiredEmptyAlbum(t *testing.T) {
	tmpDir := t.TempDir()
	conn, err := db.Open(filepath.Join(tmpDir, "test_album.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	repo := db.NewRepository(conn)
	store, err := storage.NewLocalStorage(filepath.Join(tmpDir, "uploads"))
	if err != nil {
		t.Fatalf("new storage: %v", err)
	}

	ctx := context.Background()
	now := time.Now().UTC()

	// Create one expired empty album and one active empty album (no expired images exist).
	if err := repo.CreateAlbum(ctx, db.AlbumRecord{
		ID:              "expAlb01",
		Title:           "Expired Empty",
		DeleteTokenHash: "h1",
		CreatedAt:       now.Add(-48 * time.Hour),
		ExpiresAt:       now.Add(-1 * time.Hour),
	}); err != nil {
		t.Fatalf("create expired album: %v", err)
	}
	if err := repo.CreateAlbum(ctx, db.AlbumRecord{
		ID:              "actAlb01",
		Title:           "Active Empty",
		DeleteTokenHash: "h2",
		CreatedAt:       now,
		ExpiresAt:       now.Add(24 * time.Hour),
	}); err != nil {
		t.Fatalf("create active album: %v", err)
	}

	worker := NewWorker(repo, store, time.Minute, nil)
	if _, err := worker.CleanOnce(ctx); err != nil {
		t.Fatalf("clean once: %v", err)
	}

	// Verify expired empty album was deleted directly from albums table.
	var count int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM albums WHERE id = 'expAlb01'`).Scan(&count); err != nil {
		t.Fatalf("query expired album count: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected expired empty album to be deleted, still found %d", count)
	}
	if _, err := repo.GetActiveAlbumByID(ctx, "actAlb01", now); err != nil {
		t.Fatalf("expected active album to remain, got %v", err)
	}
}
