package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when an image does not exist or has expired.
var ErrNotFound = errors.New("image not found")

// ImageRecord represents metadata for a stored image.
type ImageRecord struct {
	ID              string
	Ext             string
	MimeType        string
	SizeBytes       int64
	Width           int
	Height          int
	StorageKey      string
	DeleteTokenHash string
	CreatedAt       time.Time
	ExpiresAt       time.Time
}

// Repository manages image metadata persistence in SQLite.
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
			storage_key, delete_token_hash, created_at, expires_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, q,
		rec.ID,
		rec.Ext,
		rec.MimeType,
		rec.SizeBytes,
		rec.Width,
		rec.Height,
		rec.StorageKey,
		rec.DeleteTokenHash,
		rec.CreatedAt.UTC().Unix(),
		rec.ExpiresAt.UTC().Unix(),
	)
	if err != nil {
		return fmt.Errorf("insert image record: %w", err)
	}
	return nil
}

// GetActiveByID returns an image record if it exists and has not expired at now.
func (r *Repository) GetActiveByID(ctx context.Context, id string, now time.Time) (ImageRecord, error) {
	const q = `
		SELECT id, ext, mime_type, size_bytes, width, height,
		       storage_key, delete_token_hash, created_at, expires_at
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
		       storage_key, delete_token_hash, created_at, expires_at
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
