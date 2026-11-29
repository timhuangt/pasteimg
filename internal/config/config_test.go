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
