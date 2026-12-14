package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds application runtime settings.
type Config struct {
	Addr            string
	DataDir         string
	BaseURL         string
	TrustProxy      bool
	TrustedIPHeader string
	MaxUploadBytes  int64
	MaxStorageBytes int64
	MaxAlbumImages  int
	MinDimension    int
	MaxPixels       int64
	DefaultTTL      time.Duration
	MaxTTL          time.Duration
	CleanupInterval time.Duration
	RateLimitPerMin int
	RateLimitBurst  int
}

// Load reads configuration from environment variables with sensible defaults.
func Load() Config {
	const defaultMaxUploadBytes int64 = 10 * 1024 * 1024    // 10 MB
	const defaultMaxStorageBytes int64 = 4096 * 1024 * 1024 // 4 GB

	maxUploadBytes := defaultMaxUploadBytes
	if mb := envInt64("MAX_UPLOAD_MB", 0); mb > 0 {
		maxUploadBytes = mb * 1024 * 1024
	}

	maxStorageBytes := defaultMaxStorageBytes
	if raw := strings.TrimSpace(os.Getenv("MAX_STORAGE_MB")); raw != "" {
		if mb, err := strconv.ParseInt(raw, 10, 64); err == nil && mb >= 0 {
			maxStorageBytes = mb * 1024 * 1024
		}
	}

	trustedIPHeader := strings.ToLower(envString("TRUSTED_IP_HEADER", "x-forwarded-for"))
	switch trustedIPHeader {
	case "none", "cf-connecting-ip", "x-real-ip", "x-forwarded-for":
	default:
		trustedIPHeader = "x-forwarded-for"
	}

	cfg := Config{
		Addr:            envString("ADDR", ":8080"),
		DataDir:         envString("DATA_DIR", "./data"),
		BaseURL:         strings.TrimRight(envString("BASE_URL", ""), "/"),
		TrustProxy:      envBool("TRUST_PROXY", false),
		TrustedIPHeader: trustedIPHeader,
		MaxUploadBytes:  maxUploadBytes,
		MaxStorageBytes: maxStorageBytes,
		MaxAlbumImages:  envInt("MAX_ALBUM_IMAGES", 20),
		MinDimension:    envInt("MIN_DIMENSION", 10),               // 10x10 px
		MaxPixels:       envInt64("MAX_PIXELS", 40_000_000),        // 40 MP bomb guard
		DefaultTTL:      envDuration("DEFAULT_TTL", 7*24*time.Hour),
		MaxTTL:          envDuration("MAX_TTL", 30*24*time.Hour),
		CleanupInterval: envDuration("CLEANUP_INTERVAL", 10*time.Minute),
		RateLimitPerMin: envInt("RATE_LIMIT_PER_MIN", 30),
		RateLimitBurst:  envInt("RATE_LIMIT_BURST", 20),
	}

	if cfg.MaxAlbumImages <= 0 {
		cfg.MaxAlbumImages = 20
	}

	if cfg.DefaultTTL <= 0 || cfg.DefaultTTL > cfg.MaxTTL {
		cfg.DefaultTTL = 7 * 24 * time.Hour
	}
	if cfg.MaxTTL <= 0 {
		cfg.MaxTTL = 30 * 24 * time.Hour
	}
	if cfg.CleanupInterval <= 0 {
		cfg.CleanupInterval = 10 * time.Minute
	}
	return cfg
}

// DBPath returns the SQLite database file path.
func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "pasteimg.db")
}

// UploadsDir returns the root directory for stored image files.
func (c Config) UploadsDir() string {
	return filepath.Join(c.DataDir, "uploads")
}

func envString(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envInt64(key string, fallback int64) int64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
