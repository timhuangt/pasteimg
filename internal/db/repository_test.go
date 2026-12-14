package db

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func openTestRepo(t *testing.T) *Repository {
	t.Helper()
	conn, err := Open(filepath.Join(t.TempDir(), "repo_test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return NewRepository(conn)
}

func TestCreateImageWithQuotas_ConcurrentAlbumLimit(t *testing.T) {
	repo := openTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	if err := repo.CreateAlbum(ctx, AlbumRecord{
		ID:              "albRace1",
		Title:           "Race Album",
		DeleteTokenHash: "hash",
		CreatedAt:       now,
		ExpiresAt:       now.Add(24 * time.Hour),
	}); err != nil {
		t.Fatalf("create album: %v", err)
	}

	const workers = 10
	const maxAlbum = 3
	var succeeded atomic.Int32
	var fullErrors atomic.Int32

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			err := repo.CreateImageWithQuotas(ctx, ImageRecord{
				ID:              fmt.Sprintf("img%05d", idx),
				Ext:             "png",
				MimeType:        "image/png",
				SizeBytes:       100,
				Width:           16,
				Height:          16,
				StorageKey:      fmt.Sprintf("im/g0/img%05d.png", idx),
				AlbumID:         "albRace1",
				SortOrder:       idx,
				DeleteTokenHash: "tok",
				CreatedAt:       now,
				ExpiresAt:       now.Add(24 * time.Hour),
			}, maxAlbum, 0, now)
			switch {
			case err == nil:
				succeeded.Add(1)
			case errors.Is(err, ErrAlbumFull):
				fullErrors.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if succeeded.Load() != maxAlbum {
		t.Fatalf("expected exactly %d images accepted, got %d", maxAlbum, succeeded.Load())
	}
	if fullErrors.Load() != workers-maxAlbum {
		t.Fatalf("expected %d ErrAlbumFull errors, got %d", workers-maxAlbum, fullErrors.Load())
	}
}

func TestCreateImageWithQuotas_ConcurrentStorageQuota(t *testing.T) {
	repo := openTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	const workers = 8
	const maxStorage = int64(250) // allows at most 2 images of 100 bytes each
	var succeeded atomic.Int32
	var quotaErrors atomic.Int32

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			err := repo.CreateImageWithQuotas(ctx, ImageRecord{
				ID:              fmt.Sprintf("sto%05d", idx),
				Ext:             "png",
				MimeType:        "image/png",
				SizeBytes:       100,
				Width:           16,
				Height:          16,
				StorageKey:      fmt.Sprintf("st/o0/sto%05d.png", idx),
				DeleteTokenHash: "tok",
				CreatedAt:       now,
				ExpiresAt:       now.Add(24 * time.Hour),
			}, 0, maxStorage, now)
			switch {
			case err == nil:
				succeeded.Add(1)
			case errors.Is(err, ErrStorageQuotaExceeded):
				quotaErrors.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if succeeded.Load() != 2 {
		t.Fatalf("expected exactly 2 images under 250B quota, got %d", succeeded.Load())
	}
	if quotaErrors.Load() != workers-2 {
		t.Fatalf("expected %d ErrStorageQuotaExceeded errors, got %d", workers-2, quotaErrors.Load())
	}
}

func TestCreateImageWithQuotas_DeletedAlbumRejected(t *testing.T) {
	repo := openTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	err := repo.CreateImageWithQuotas(ctx, ImageRecord{
		ID:              "orph0001",
		Ext:             "png",
		MimeType:        "image/png",
		SizeBytes:       100,
		Width:           16,
		Height:          16,
		StorageKey:      "or/ph/orph0001.png",
		AlbumID:         "missing1",
		DeleteTokenHash: "tok",
		CreatedAt:       now,
		ExpiresAt:       now.Add(24 * time.Hour),
	}, 20, 0, now)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing/deleted album, got %v", err)
	}
}
