package storage

import (
	"context"
	"testing"
)

func TestLocalStorage_PathTraversalRejected(t *testing.T) {
	store, err := NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatalf("new storage: %v", err)
	}

	ctx := context.Background()
	badKeys := []string{
		"../secret.png",
		"../../etc/passwd",
		"/etc/passwd",
		"ab/../../../escape.png",
		".",
	}

	for _, key := range badKeys {
		if err := store.Save(ctx, key, []byte("x")); err == nil {
			t.Errorf("expected Save to reject traversal key %q", key)
		}
		if _, err := store.Open(ctx, key); err == nil {
			t.Errorf("expected Open to reject traversal key %q", key)
		}
		if err := store.Delete(ctx, key); err == nil {
			t.Errorf("expected Delete to reject traversal key %q", key)
		}
	}
}
