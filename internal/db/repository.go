package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when an image or album does not exist or has expired.
var (
	ErrNotFound             = errors.New("not found")
	ErrAlbumFull            = errors.New("album full")
	ErrStorageQuotaExceeded = errors.New("storage quota exceeded")
)

// ImageRecord represents metadata for a stored image.
type ImageRecord struct {
	ID              string
	Ext             string
	MimeType        string
	SizeBytes       int64
	Width           int
	Height          int
	StorageKey      string
	ThumbKey        string
	AlbumID         string
	SortOrder       int
	DeleteTokenHash string
	CreatedAt       time.Time
	ExpiresAt       time.Time
}

// AlbumRecord represents metadata for an image album.
type AlbumRecord struct {
	ID              string
	Title           string
	DeleteTokenHash string
	CreatedAt       time.Time
	ExpiresAt       time.Time
}

// Repository manages image and album metadata persistence in SQLite.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a Repository backed by the given SQLite connection.
func NewRepository(conn *sql.DB) *Repository {
	return &Repository{db: conn}
}

// Ping verifies database connectivity.
func (r *Repository) Ping(ctx context.Context) error {
	return r.db.PingContext(ctx)
}

// Create inserts a new image record.
func (r *Repository) Create(ctx context.Context, rec ImageRecord) error {
	const q = `
		INSERT INTO images (
			id, ext, mime_type, size_bytes, width, height,
			storage_key, thumb_key, album_id, sort_order,
			delete_token_hash, created_at, expires_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, q,
		rec.ID,
		rec.Ext,
		rec.MimeType,
		rec.SizeBytes,
		rec.Width,
		rec.Height,
		rec.StorageKey,
		rec.ThumbKey,
		rec.AlbumID,
		rec.SortOrder,
		rec.DeleteTokenHash,
		rec.CreatedAt.UTC().Unix(),
		rec.ExpiresAt.UTC().Unix(),
	)
	if err != nil {
		return fmt.Errorf("insert image record: %w", err)
	}
	return nil
}

// CreateImageWithQuotas atomically validates album image count and global active storage quota
// inside a single SQLite transaction before inserting the image record, preventing TOCTOU races.
func (r *Repository) CreateImageWithQuotas(
	ctx context.Context,
	rec ImageRecord,
	maxAlbumImages int,
	maxStorageBytes int64,
	now time.Time,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create image tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if rec.AlbumID != "" {
		var exists int
		err := tx.QueryRowContext(
			ctx,
			`SELECT 1 FROM albums WHERE id = ? AND expires_at > ?`,
			rec.AlbumID,
			now.UTC().Unix(),
		).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("verify active album in tx: %w", err)
		}

		if maxAlbumImages > 0 {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM images WHERE album_id = ?`, rec.AlbumID).Scan(&count); err != nil {
				return fmt.Errorf("count album images in tx: %w", err)
			}
			if count >= maxAlbumImages {
				return ErrAlbumFull
			}
		}
	}

	if maxStorageBytes > 0 {
		var used int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes), 0) FROM images WHERE expires_at > ?`, now.UTC().Unix()).Scan(&used); err != nil {
			return fmt.Errorf("sum active bytes in tx: %w", err)
		}
		if used+rec.SizeBytes > maxStorageBytes {
			return ErrStorageQuotaExceeded
		}
	}

	const q = `
		INSERT INTO images (
			id, ext, mime_type, size_bytes, width, height,
			storage_key, thumb_key, album_id, sort_order,
			delete_token_hash, created_at, expires_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	if _, err := tx.ExecContext(ctx, q,
		rec.ID,
		rec.Ext,
		rec.MimeType,
		rec.SizeBytes,
		rec.Width,
		rec.Height,
		rec.StorageKey,
		rec.ThumbKey,
		rec.AlbumID,
		rec.SortOrder,
		rec.DeleteTokenHash,
		rec.CreatedAt.UTC().Unix(),
		rec.ExpiresAt.UTC().Unix(),
	); err != nil {
		return fmt.Errorf("insert image record: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit create image tx: %w", err)
	}
	return nil
}

// GetActiveByID returns an image record if it exists and has not expired at now.
func (r *Repository) GetActiveByID(ctx context.Context, id string, now time.Time) (ImageRecord, error) {
	const q = `
		SELECT id, ext, mime_type, size_bytes, width, height,
		       storage_key, thumb_key, album_id, sort_order,
		       delete_token_hash, created_at, expires_at
		FROM images
		WHERE id = ? AND expires_at > ?
	`
	row := r.db.QueryRowContext(ctx, q, id, now.UTC().Unix())
	return scanImage(row)
}

// DeleteByID removes an image record by ID.
func (r *Repository) DeleteByID(ctx context.Context, id string) error {
	const q = `DELETE FROM images WHERE id = ?`
	if _, err := r.db.ExecContext(ctx, q, id); err != nil {
		return fmt.Errorf("delete image record: %w", err)
	}
	return nil
}

// TotalActiveBytes returns the total stored bytes of non-expired images at now.
func (r *Repository) TotalActiveBytes(ctx context.Context, now time.Time) (int64, error) {
	const q = `SELECT COALESCE(SUM(size_bytes), 0) FROM images WHERE expires_at > ?`
	var total int64
	if err := r.db.QueryRowContext(ctx, q, now.UTC().Unix()).Scan(&total); err != nil {
		return 0, fmt.Errorf("sum active image bytes: %w", err)
	}
	return total, nil
}

// ListExpired returns up to limit expired image records as of now.
func (r *Repository) ListExpired(ctx context.Context, now time.Time, limit int) ([]ImageRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	const q = `
		SELECT id, ext, mime_type, size_bytes, width, height,
		       storage_key, thumb_key, album_id, sort_order,
		       delete_token_hash, created_at, expires_at
		FROM images
		WHERE expires_at <= ?
		ORDER BY expires_at ASC
		LIMIT ?
	`
	rows, err := r.db.QueryContext(ctx, q, now.UTC().Unix(), limit)
	if err != nil {
		return nil, fmt.Errorf("query expired images: %w", err)
	}
	defer rows.Close()

	var results []ImageRecord
	for rows.Next() {
		rec, err := scanImage(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate expired images: %w", err)
	}
	return results, nil
}

// CreateAlbum inserts a new album record.
func (r *Repository) CreateAlbum(ctx context.Context, rec AlbumRecord) error {
	const q = `
		INSERT INTO albums (id, title, delete_token_hash, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, q,
		rec.ID,
		rec.Title,
		rec.DeleteTokenHash,
		rec.CreatedAt.UTC().Unix(),
		rec.ExpiresAt.UTC().Unix(),
	)
	if err != nil {
		return fmt.Errorf("insert album record: %w", err)
	}
	return nil
}

// GetActiveAlbumByID returns an album if it exists and has not expired at now.
func (r *Repository) GetActiveAlbumByID(ctx context.Context, id string, now time.Time) (AlbumRecord, error) {
	const q = `
		SELECT id, title, delete_token_hash, created_at, expires_at
		FROM albums
		WHERE id = ? AND expires_at > ?
	`
	row := r.db.QueryRowContext(ctx, q, id, now.UTC().Unix())
	return scanAlbum(row)
}

// ListAlbumImages returns all active images belonging to albumID ordered by sort_order, created_at.
func (r *Repository) ListAlbumImages(ctx context.Context, albumID string, now time.Time) ([]ImageRecord, error) {
	const q = `
		SELECT id, ext, mime_type, size_bytes, width, height,
		       storage_key, thumb_key, album_id, sort_order,
		       delete_token_hash, created_at, expires_at
		FROM images
		WHERE album_id = ? AND expires_at > ?
		ORDER BY sort_order ASC, created_at ASC
	`
	rows, err := r.db.QueryContext(ctx, q, albumID, now.UTC().Unix())
	if err != nil {
		return nil, fmt.Errorf("query album images: %w", err)
	}
	defer rows.Close()

	var results []ImageRecord
	for rows.Next() {
		rec, err := scanImage(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate album images: %w", err)
	}
	return results, nil
}

// CountAlbumImages returns the number of images currently attached to albumID.
func (r *Repository) CountAlbumImages(ctx context.Context, albumID string) (int, error) {
	const q = `SELECT COUNT(*) FROM images WHERE album_id = ?`
	var count int
	if err := r.db.QueryRowContext(ctx, q, albumID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count album images: %w", err)
	}
	return count, nil
}

// DeleteAlbumByID removes an album record by ID.
func (r *Repository) DeleteAlbumByID(ctx context.Context, id string) error {
	const q = `DELETE FROM albums WHERE id = ?`
	if _, err := r.db.ExecContext(ctx, q, id); err != nil {
		return fmt.Errorf("delete album record: %w", err)
	}
	return nil
}

// UpdateAlbumTitle updates the title of an album.
func (r *Repository) UpdateAlbumTitle(ctx context.Context, id, title string) error {
	const q = `UPDATE albums SET title = ? WHERE id = ?`
	if _, err := r.db.ExecContext(ctx, q, title, id); err != nil {
		return fmt.Errorf("update album title: %w", err)
	}
	return nil
}

// GetAlbumImageByID returns an image only if it belongs to albumID.
func (r *Repository) GetAlbumImageByID(ctx context.Context, albumID, imageID string) (ImageRecord, error) {
	const q = `
		SELECT id, ext, mime_type, size_bytes, width, height,
		       storage_key, thumb_key, album_id, sort_order,
		       delete_token_hash, created_at, expires_at
		FROM images
		WHERE id = ? AND album_id = ?
	`
	row := r.db.QueryRowContext(ctx, q, imageID, albumID)
	return scanImage(row)
}

// DeleteAlbumImageByID removes an image only if it belongs to albumID.
func (r *Repository) DeleteAlbumImageByID(ctx context.Context, albumID, imageID string) error {
	const q = `DELETE FROM images WHERE id = ? AND album_id = ?`
	if _, err := r.db.ExecContext(ctx, q, imageID, albumID); err != nil {
		return fmt.Errorf("delete album image: %w", err)
	}
	return nil
}

// ReorderAlbumImages updates sort_order for images belonging to albumID in a single transaction.
func (r *Repository) ReorderAlbumImages(ctx context.Context, albumID string, imageIDs []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin reorder tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `UPDATE images SET sort_order = ? WHERE id = ? AND album_id = ?`)
	if err != nil {
		return fmt.Errorf("prepare reorder stmt: %w", err)
	}
	defer stmt.Close()

	for idx, imgID := range imageIDs {
		if _, err := stmt.ExecContext(ctx, idx, imgID, albumID); err != nil {
			return fmt.Errorf("update sort_order for %s: %w", imgID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit reorder tx: %w", err)
	}
	return nil
}

// DeleteExpiredAlbums removes expired album records as of now and returns the count removed.
func (r *Repository) DeleteExpiredAlbums(ctx context.Context, now time.Time) (int64, error) {
	const q = `DELETE FROM albums WHERE expires_at <= ?`
	res, err := r.db.ExecContext(ctx, q, now.UTC().Unix())
	if err != nil {
		return 0, fmt.Errorf("delete expired albums: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanImage(s scanner) (ImageRecord, error) {
	var rec ImageRecord
	var createdUnix, expiresUnix int64
	err := s.Scan(
		&rec.ID,
		&rec.Ext,
		&rec.MimeType,
		&rec.SizeBytes,
		&rec.Width,
		&rec.Height,
		&rec.StorageKey,
		&rec.ThumbKey,
		&rec.AlbumID,
		&rec.SortOrder,
		&rec.DeleteTokenHash,
		&createdUnix,
		&expiresUnix,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ImageRecord{}, ErrNotFound
	}
	if err != nil {
		return ImageRecord{}, fmt.Errorf("scan image record: %w", err)
	}
	rec.CreatedAt = time.Unix(createdUnix, 0).UTC()
	rec.ExpiresAt = time.Unix(expiresUnix, 0).UTC()
	return rec, nil
}

func scanAlbum(s scanner) (AlbumRecord, error) {
	var rec AlbumRecord
	var createdUnix, expiresUnix int64
	err := s.Scan(
		&rec.ID,
		&rec.Title,
		&rec.DeleteTokenHash,
		&createdUnix,
		&expiresUnix,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AlbumRecord{}, ErrNotFound
	}
	if err != nil {
		return AlbumRecord{}, fmt.Errorf("scan album record: %w", err)
	}
	rec.CreatedAt = time.Unix(createdUnix, 0).UTC()
	rec.ExpiresAt = time.Unix(expiresUnix, 0).UTC()
	return rec, nil
}
