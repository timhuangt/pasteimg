package handler

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pasteimg/internal/config"
	"pasteimg/internal/db"
	"pasteimg/internal/middleware"
	"pasteimg/internal/storage"
	"pasteimg/web"
)

func setupTestServer(t *testing.T) http.Handler {
	t.Helper()
	tmpDir := t.TempDir()

	cfg := config.Config{
		Addr:            ":0",
		DataDir:         tmpDir,
		MaxUploadBytes:  10 * 1024 * 1024,
		MinDimension:    10,
		MaxPixels:       40_000_000,
		DefaultTTL:      7 * 24 * time.Hour,
		MaxTTL:          30 * 24 * time.Hour,
		CleanupInterval: 10 * time.Minute,
		RateLimitPerMin: 100,
		RateLimitBurst:  50,
	}

	conn, err := db.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	store, err := storage.NewLocalStorage(filepath.Join(tmpDir, "uploads"))
	if err != nil {
		t.Fatalf("new storage: %v", err)
	}

	tmpls, err := web.ParseTemplates()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	staticFS, err := web.StaticFS()
	if err != nil {
		t.Fatalf("static fs: %v", err)
	}

	limiter := middleware.NewRateLimiter(cfg.RateLimitPerMin, cfg.RateLimitBurst, false)
	srv := NewServer(cfg, db.NewRepository(conn), store, limiter, tmpls, staticFS, nil)
	return srv.Routes()
}

func encodeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeUploadRequest(t *testing.T, fileBytes []byte, expiresIn string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	if expiresIn != "" {
		if err := writer.WriteField("expires_in", expiresIn); err != nil {
			t.Fatalf("write expires_in: %v", err)
		}
	}
	part, err := writer.CreateFormFile("file", "sample.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(fileBytes); err != nil {
		t.Fatalf("write file bytes: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/images", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.RemoteAddr = "127.0.0.1:12345"
	return req
}

func TestUploadViewRawDeleteLifecycle(t *testing.T) {
	h := setupTestServer(t)

	// 1. Valid 10x10 PNG upload with default TTL (7d).
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeUploadRequest(t, encodeTestPNG(t, 10, 10), ""))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp uploadResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Width != 10 || resp.Height != 10 || resp.DeleteToken == "" {
		t.Fatalf("unexpected upload response: %+v", resp)
	}

	// 2. View page renders OG image tag.
	viewRec := httptest.NewRecorder()
	h.ServeHTTP(viewRec, httptest.NewRequest(http.MethodGet, "/i/"+resp.ID, nil))
	if viewRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on view page, got %d", viewRec.Code)
	}
	if !strings.Contains(viewRec.Body.String(), "og:image") {
		t.Fatalf("expected og:image meta tag in view page")
	}

	// 3. Raw endpoint returns image with security headers.
	rawRec := httptest.NewRecorder()
	h.ServeHTTP(rawRec, httptest.NewRequest(http.MethodGet, "/raw/"+resp.ID+".png", nil))
	if rawRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on raw endpoint, got %d", rawRec.Code)
	}
	if rawRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected nosniff header")
	}
	if !strings.Contains(rawRec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("expected sandbox CSP header")
	}

	// 4. Delete with wrong token fails with 403.
	delBad := httptest.NewRequest(http.MethodDelete, "/api/images/"+resp.ID, nil)
	delBad.Header.Set("X-Delete-Token", "wrong-token")
	delBadRec := httptest.NewRecorder()
	h.ServeHTTP(delBadRec, delBad)
	if delBadRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong token, got %d", delBadRec.Code)
	}

	// 5. Delete with valid token succeeds with 204.
	delOK := httptest.NewRequest(http.MethodDelete, "/api/images/"+resp.ID, nil)
	delOK.Header.Set("X-Delete-Token", resp.DeleteToken)
	delOKRec := httptest.NewRecorder()
	h.ServeHTTP(delOKRec, delOK)
	if delOKRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for valid delete, got %d", delOKRec.Code)
	}

	// 6. Deleted image returns 404.
	afterRec := httptest.NewRecorder()
	h.ServeHTTP(afterRec, httptest.NewRequest(http.MethodGet, "/raw/"+resp.ID+".png", nil))
	if afterRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", afterRec.Code)
	}
}

func TestUploadValidationErrors(t *testing.T) {
	h := setupTestServer(t)

	t.Run("rejects 9x10 image", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeUploadRequest(t, encodeTestPNG(t, 9, 10), ""))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("rejects TTL > 30d", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeUploadRequest(t, encodeTestPNG(t, 16, 16), "31d"))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for 31d TTL, got %d", rec.Code)
		}
	})

	t.Run("accepts TTL = 30d", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeUploadRequest(t, encodeTestPNG(t, 16, 16), "30d"))
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201 for 30d TTL, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("rejects file larger than 10MB", func(t *testing.T) {
		oversized := make([]byte, 10*1024*1024+1)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeUploadRequest(t, oversized, ""))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected 413 for >10MB file, got %d", rec.Code)
		}
	})
}

func TestMultiLanguageRendering(t *testing.T) {
	h := setupTestServer(t)

	t.Run("renders Traditional Chinese by default", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `lang="zh-Hant"`) || !strings.Contains(body, "直接貼上圖片") {
			t.Fatalf("expected Traditional Chinese content")
		}
	})

	t.Run("renders English via query param and sets lang cookie", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?lang=en", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `lang="en"`) || !strings.Contains(body, "Paste an image directly") {
			t.Fatalf("expected English content")
		}
		if !strings.Contains(rec.Header().Get("Set-Cookie"), "lang=en") {
			t.Fatalf("expected lang=en cookie to be set")
		}
	})

	t.Run("renders Japanese via Accept-Language header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", "ja-JP,ja;q=0.9")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `lang="ja"`) || !strings.Contains(body, "画像を直接貼り付け") {
			t.Fatalf("expected Japanese content")
		}
	})

	t.Run("renders localized 404 page", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/i/nonexist1?lang=ja", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "画像が見つかりません") {
			t.Fatalf("expected Japanese 404 page")
		}
	})
}

func TestHTMLSecurityHeadersAndStorageQuota(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := config.Config{
		Addr:            ":0",
		DataDir:         tmpDir,
		MaxUploadBytes:  10 * 1024 * 1024,
		MaxStorageBytes: 50, // intentionally tiny quota to trigger 507
		MinDimension:    10,
		MaxPixels:       40_000_000,
		DefaultTTL:      7 * 24 * time.Hour,
		MaxTTL:          30 * 24 * time.Hour,
		CleanupInterval: 10 * time.Minute,
		RateLimitPerMin: 100,
		RateLimitBurst:  50,
	}

	conn, err := db.Open(filepath.Join(tmpDir, "quota.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	store, err := storage.NewLocalStorage(filepath.Join(tmpDir, "uploads"))
	if err != nil {
		t.Fatalf("new storage: %v", err)
	}
	tmpls, err := web.ParseTemplates()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	staticFS, err := web.StaticFS()
	if err != nil {
		t.Fatalf("static fs: %v", err)
	}

	limiter := middleware.NewRateLimiter(cfg.RateLimitPerMin, cfg.RateLimitBurst, false)
	h := NewServer(cfg, db.NewRepository(conn), store, limiter, tmpls, staticFS, nil).Routes()

	t.Run("HTML pages enforce strict CSP without unsafe-inline", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
			t.Fatalf("unexpected HTML CSP header: %q", csp)
		}
	})

	t.Run("rejects upload with 507 when global storage quota exceeded", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeUploadRequest(t, encodeTestPNG(t, 16, 16), ""))
		if rec.Code != http.StatusInsufficientStorage {
			t.Fatalf("expected 507 Insufficient Storage, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
