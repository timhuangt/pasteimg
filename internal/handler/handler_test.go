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
		MaxAlbumImages:  2,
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

	limiter := middleware.NewRateLimiter(cfg.RateLimitPerMin, cfg.RateLimitBurst, false, "none")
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
	cc := rawRec.Header().Get("Cache-Control")
	if strings.Contains(cc, "immutable") || !strings.Contains(cc, "max-age=300") {
		t.Fatalf("unexpected raw Cache-Control header: %q", cc)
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

	limiter := middleware.NewRateLimiter(cfg.RateLimitPerMin, cfg.RateLimitBurst, false, "none")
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

func makeAlbumUploadRequest(t *testing.T, fileBytes []byte, albumID, albumToken string, sortOrder string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	_ = writer.WriteField("album_id", albumID)
	_ = writer.WriteField("sort_order", sortOrder)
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
	if albumToken != "" {
		req.Header.Set("X-Album-Token", albumToken)
	}
	req.RemoteAddr = "127.0.0.1:12345"
	return req
}

func TestAlbumLifecycleAndThumbnails(t *testing.T) {
	h := setupTestServer(t) // MaxAlbumImages = 2

	// 1. Create album.
	createReq := httptest.NewRequest(http.MethodPost, "/api/albums", strings.NewReader(`{"title":"Trip Photos","expires_in":"7d"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.RemoteAddr = "127.0.0.1:12345"
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating album, got %d: %s", createRec.Code, createRec.Body.String())
	}

	var album createAlbumResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &album); err != nil {
		t.Fatalf("unmarshal album response: %v", err)
	}
	if album.ID == "" || album.DeleteToken == "" || album.Title != "Trip Photos" {
		t.Fatalf("unexpected album response: %+v", album)
	}

	// 2. Upload with wrong album token rejected (403).
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, makeAlbumUploadRequest(t, encodeTestPNG(t, 20, 20), album.ID, "bad-token", "0"))
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong album token, got %d", badRec.Code)
	}

	// 3. Upload 2 images (reaching MaxAlbumImages = 2).
	var uploadedIDs []string
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeAlbumUploadRequest(t, encodeTestPNG(t, 64, 48), album.ID, album.DeleteToken, string(rune('0'+i))))
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201 for album image %d, got %d: %s", i, rec.Code, rec.Body.String())
		}
		var up uploadResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
			t.Fatalf("unmarshal upload: %v", err)
		}
		if up.AlbumID != album.ID || up.ThumbURL == "" {
			t.Fatalf("expected album_id and thumb_url in response: %+v", up)
		}
		uploadedIDs = append(uploadedIDs, up.ID)
	}

	// 4. Third image exceeds MaxAlbumImages (2) -> 400.
	overRec := httptest.NewRecorder()
	h.ServeHTTP(overRec, makeAlbumUploadRequest(t, encodeTestPNG(t, 20, 20), album.ID, album.DeleteToken, "2"))
	if overRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when album is full, got %d", overRec.Code)
	}

	// 5. Thumbnail endpoint serves JPEG with security headers.
	thumbRec := httptest.NewRecorder()
	h.ServeHTTP(thumbRec, httptest.NewRequest(http.MethodGet, "/thumb/"+uploadedIDs[0]+".jpg", nil))
	if thumbRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on thumbnail, got %d", thumbRec.Code)
	}
	if thumbRec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("expected image/jpeg thumbnail, got %q", thumbRec.Header().Get("Content-Type"))
	}

	// 6. Album view page renders title, cover og:image, and image IDs.
	viewRec := httptest.NewRecorder()
	h.ServeHTTP(viewRec, httptest.NewRequest(http.MethodGet, "/a/"+album.ID, nil))
	if viewRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on album page, got %d", viewRec.Code)
	}
	body := viewRec.Body.String()
	if !strings.Contains(body, "Trip Photos") || !strings.Contains(body, uploadedIDs[0]) || !strings.Contains(body, uploadedIDs[1]) {
		t.Fatalf("album view page missing expected title or image IDs")
	}

	// 6a. Rename album title via PATCH /api/albums/{id}.
	renameReq := httptest.NewRequest(http.MethodPatch, "/api/albums/"+album.ID, strings.NewReader(`{"title":"Tokyo 2026"}`))
	renameReq.Header.Set("Content-Type", "application/json")
	renameReq.Header.Set("X-Delete-Token", album.DeleteToken)
	renameReq.RemoteAddr = "127.0.0.1:12345"
	renameRec := httptest.NewRecorder()
	h.ServeHTTP(renameRec, renameReq)
	if renameRec.Code != http.StatusOK {
		t.Fatalf("expected 200 renaming album, got %d: %s", renameRec.Code, renameRec.Body.String())
	}

	// 6b. Reorder album images (swap order so uploadedIDs[1] becomes cover).
	orderBody := `{"image_ids":["` + uploadedIDs[1] + `","` + uploadedIDs[0] + `"]}`
	orderReq := httptest.NewRequest(http.MethodPatch, "/api/albums/"+album.ID+"/order", strings.NewReader(orderBody))
	orderReq.Header.Set("Content-Type", "application/json")
	orderReq.Header.Set("X-Delete-Token", album.DeleteToken)
	orderReq.RemoteAddr = "127.0.0.1:12345"
	orderRec := httptest.NewRecorder()
	h.ServeHTTP(orderRec, orderReq)
	if orderRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 reordering album, got %d: %s", orderRec.Code, orderRec.Body.String())
	}

	viewAfterReorder := httptest.NewRecorder()
	h.ServeHTTP(viewAfterReorder, httptest.NewRequest(http.MethodGet, "/a/"+album.ID, nil))
	reorderedBody := viewAfterReorder.Body.String()
	if !strings.Contains(reorderedBody, "Tokyo 2026") {
		t.Fatalf("expected updated title Tokyo 2026 in album page")
	}
	if !strings.Contains(reorderedBody, `og:image" content="http://example.com/raw/`+uploadedIDs[1]+`.png"`) {
		t.Fatalf("expected reordered cover og:image to be %s", uploadedIDs[1])
	}

	// 6c. Delete single image from album via DELETE /api/albums/{id}/images/{image_id}.
	delSingleReq := httptest.NewRequest(http.MethodDelete, "/api/albums/"+album.ID+"/images/"+uploadedIDs[1], nil)
	delSingleReq.Header.Set("X-Delete-Token", album.DeleteToken)
	delSingleReq.RemoteAddr = "127.0.0.1:12345"
	delSingleRec := httptest.NewRecorder()
	h.ServeHTTP(delSingleRec, delSingleReq)
	if delSingleRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting single album image, got %d", delSingleRec.Code)
	}
	deletedSingleRaw := httptest.NewRecorder()
	h.ServeHTTP(deletedSingleRaw, httptest.NewRequest(http.MethodGet, "/raw/"+uploadedIDs[1]+".png", nil))
	if deletedSingleRaw.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for deleted single album image, got %d", deletedSingleRaw.Code)
	}
	remainingRaw := httptest.NewRecorder()
	h.ServeHTTP(remainingRaw, httptest.NewRequest(http.MethodGet, "/raw/"+uploadedIDs[0]+".png", nil))
	if remainingRaw.Code != http.StatusOK {
		t.Fatalf("expected remaining album image to still return 200, got %d", remainingRaw.Code)
	}

	// 7. Delete album removes album, images, and thumbnails.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/albums/"+album.ID, nil)
	delReq.Header.Set("X-Delete-Token", album.DeleteToken)
	delReq.RemoteAddr = "127.0.0.1:12345"
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting album, got %d", delRec.Code)
	}

	afterAlbum := httptest.NewRecorder()
	h.ServeHTTP(afterAlbum, httptest.NewRequest(http.MethodGet, "/a/"+album.ID, nil))
	if afterAlbum.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after album delete, got %d", afterAlbum.Code)
	}
	afterRaw := httptest.NewRecorder()
	h.ServeHTTP(afterRaw, httptest.NewRequest(http.MethodGet, "/raw/"+uploadedIDs[0]+".png", nil))
	if afterRaw.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for deleted album image raw, got %d", afterRaw.Code)
	}
}
