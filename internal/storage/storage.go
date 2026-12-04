package storage

import (
	"context"
	"io"
)

// Storage defines the persistence interface for image blobs.
// Implementations can target local disk or S3-compatible object storage.
type Storage interface {
	KeyFor(id, ext string) string
	ThumbKeyFor(id string) string
	Save(ctx context.Context, key string, data []byte) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}
