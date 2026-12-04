package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// LocalStorage stores image blobs on the local filesystem using sharded directories.
type LocalStorage struct {
	baseDir string
}

// NewLocalStorage creates a LocalStorage rooted at baseDir.
func NewLocalStorage(baseDir string) (*LocalStorage, error) {
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("resolve storage dir: %w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("create storage dir: %w", err)
	}
	return &LocalStorage{baseDir: abs}, nil
}

// KeyFor builds a 2-level sharded relative path like "ab/cd/abcdefgh.png".
func (l *LocalStorage) KeyFor(id, ext string) string {
	if len(id) >= 4 {
		return filepath.ToSlash(filepath.Join(id[0:2], id[2:4], id+"."+ext))
	}
	return id + "." + ext
}

// ThumbKeyFor builds a sharded relative path for a JPEG thumbnail.
func (l *LocalStorage) ThumbKeyFor(id string) string {
	if len(id) >= 4 {
		return filepath.ToSlash(filepath.Join("thumb", id[0:2], id[2:4], id+".jpg"))
	}
	return filepath.ToSlash(filepath.Join("thumb", id+".jpg"))
}

// Save writes data atomically to the destination path under baseDir.
func (l *LocalStorage) Save(_ context.Context, key string, data []byte) error {
	fullPath, err := l.resolvePath(key)
	if err != nil {
		return err
	}
	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create shard dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := os.Rename(tmpPath, fullPath); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanupTmp = false
	return nil
}

// Open returns a reader for the stored file.
func (l *LocalStorage) Open(_ context.Context, key string) (io.ReadCloser, error) {
	fullPath, err := l.resolvePath(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Delete removes the stored file if it exists.
func (l *LocalStorage) Delete(_ context.Context, key string) error {
	fullPath, err := l.resolvePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove file: %w", err)
	}
	return nil
}

func (l *LocalStorage) resolvePath(key string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(key))
	if cleaned == "." || strings.HasPrefix(cleaned, "..") || filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("invalid storage key: %q", key)
	}
	full := filepath.Join(l.baseDir, cleaned)
	rel, err := filepath.Rel(l.baseDir, full)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("storage key escapes base dir: %q", key)
	}
	return full, nil
}
