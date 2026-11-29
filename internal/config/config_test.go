package config

import "testing"

func TestLoadMaxUpload(t *testing.T) {
	t.Run("defaults to 10MB", func(t *testing.T) {
		t.Setenv("MAX_UPLOAD_BYTES", "")
		t.Setenv("MAX_UPLOAD_MB", "")
		cfg := Load()
		if cfg.MaxUploadBytes != 10*1024*1024 {
			t.Fatalf("expected 10MB, got %d", cfg.MaxUploadBytes)
		}
	})

	t.Run("respects MAX_UPLOAD_MB", func(t *testing.T) {
		t.Setenv("MAX_UPLOAD_BYTES", "")
		t.Setenv("MAX_UPLOAD_MB", "25")
		cfg := Load()
		if cfg.MaxUploadBytes != 25*1024*1024 {
			t.Fatalf("expected 25MB, got %d", cfg.MaxUploadBytes)
		}
	})

	t.Run("MAX_UPLOAD_BYTES takes precedence over MAX_UPLOAD_MB", func(t *testing.T) {
		t.Setenv("MAX_UPLOAD_MB", "25")
		t.Setenv("MAX_UPLOAD_BYTES", "2097152")
		cfg := Load()
		if cfg.MaxUploadBytes != 2097152 {
			t.Fatalf("expected 2097152, got %d", cfg.MaxUploadBytes)
		}
	})
}

func TestLoadMaxStorage(t *testing.T) {
	t.Run("defaults to 4096MB", func(t *testing.T) {
		t.Setenv("MAX_STORAGE_BYTES", "")
		t.Setenv("MAX_STORAGE_MB", "")
		cfg := Load()
		if cfg.MaxStorageBytes != 4096*1024*1024 {
			t.Fatalf("expected 4096MB, got %d", cfg.MaxStorageBytes)
		}
	})

	t.Run("zero disables quota", func(t *testing.T) {
		t.Setenv("MAX_STORAGE_BYTES", "")
		t.Setenv("MAX_STORAGE_MB", "0")
		cfg := Load()
		if cfg.MaxStorageBytes != 0 {
			t.Fatalf("expected 0, got %d", cfg.MaxStorageBytes)
		}
	})
}
