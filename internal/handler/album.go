package handler

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"pasteimg/internal/db"
	"pasteimg/internal/i18n"
)

type createAlbumRequest struct {
	Title     string `json:"title"`
	ExpiresIn string `json:"expires_in"`
}

type createAlbumResponse struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	CreatedAt   string `json:"created_at"`
	ExpiresAt   string `json:"expires_at"`
	DeleteToken string `json:"delete_token"`
	MaxImages   int    `json:"max_images"`
}

type albumImageView struct {
	Index     int    `json:"index"`
	ID        string `json:"id"`
	ViewURL   string `json:"view_url"`
	RawURL    string `json:"raw_url"`
	ThumbURL  string `json:"thumb_url"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	SizeHuman string `json:"size_human"`
	MimeType  string `json:"mime_type"`
}

type albumViewData struct {
	baseViewData
	ID             string
	Title          string
	DisplayTitle   string
	URL            string
	CoverRawURL    string
	ImageCount     int
	MaxAlbumImages int
	MaxSizeBytes   int64
	MaxSizeMB      int64
	MinDimension   int
	MaxPixels      int64
	MaxMP          string
	TotalSizeHuman string
	CreatedAt      string
	ExpiresAt      string
	ExpiresISO     string
	AllMarkdown    string
	Images         []albumImageView
	ImagesJSON     template.JS
}

type updateAlbumRequest struct {
	Title string `json:"title"`
}

type reorderAlbumRequest struct {
	ImageIDs []string `json:"image_ids"`
}

func (s *Server) handleCreateAlbum(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)

	var req createAlbumRequest
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "Invalid JSON payload.")
			return
		}
	} else {
		_ = r.ParseForm()
		req.Title = r.FormValue("title")
		req.ExpiresIn = r.FormValue("expires_in")
	}

	ttl, err := parseTTL(req.ExpiresIn, s.cfg.DefaultTTL, s.cfg.MaxTTL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ttl", err.Error())
		return
	}

	title := truncateRunes(strings.TrimSpace(req.Title), 100)

	deleteToken, err := generateHexToken(32)
	if err != nil {
		s.logger.Error("generate album token", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Failed to generate token.")
		return
	}

	now := s.nowFn().UTC()
	expiresAt := now.Add(ttl)

	var rec db.AlbumRecord
	var saved bool
	for attempt := 0; attempt < 5; attempt++ {
		id, err := generateBase62ID(8)
		if err != nil {
			s.logger.Error("generate album id", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Failed to generate album ID.")
			return
		}
		rec = db.AlbumRecord{
			ID:              id,
			Title:           title,
			DeleteTokenHash: hashToken(deleteToken),
			CreatedAt:       now,
			ExpiresAt:       expiresAt,
		}
		if err := s.repo.CreateAlbum(r.Context(), rec); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				continue
			}
			s.logger.Error("create album record", "error", err)
			writeError(w, http.StatusInternalServerError, "db_error", "Failed to create album.")
			return
		}
		saved = true
		break
	}
	if !saved {
		writeError(w, http.StatusInternalServerError, "id_collision", "Failed to allocate unique album ID.")
		return
	}

	base := s.baseURL(r)
	writeJSON(w, http.StatusCreated, createAlbumResponse{
		ID:          rec.ID,
		Title:       rec.Title,
		URL:         fmt.Sprintf("%s/a/%s", base, rec.ID),
		CreatedAt:   rec.CreatedAt.Format(time.RFC3339),
		ExpiresAt:   rec.ExpiresAt.Format(time.RFC3339),
		DeleteToken: deleteToken,
		MaxImages:   s.cfg.MaxAlbumImages,
	})
}

func (s *Server) authenticateAlbumToken(w http.ResponseWriter, r *http.Request) (db.AlbumRecord, bool) {
	id := r.PathValue("id")
	if !isValidID(id) {
		writeError(w, http.StatusNotFound, "not_found", "Album not found.")
		return db.AlbumRecord{}, false
	}

	token := strings.TrimSpace(r.Header.Get("X-Delete-Token"))
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing_token", "X-Delete-Token header is required.")
		return db.AlbumRecord{}, false
	}

	album, err := s.repo.GetActiveAlbumByID(r.Context(), id, s.nowFn())
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Album not found or already expired.")
		return db.AlbumRecord{}, false
	}
	if err != nil {
		s.logger.Error("lookup album", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to look up album.")
		return db.AlbumRecord{}, false
	}

	if subtle.ConstantTimeCompare([]byte(hashToken(token)), []byte(album.DeleteTokenHash)) != 1 {
		writeError(w, http.StatusForbidden, "invalid_token", "Invalid delete token.")
		return db.AlbumRecord{}, false
	}
	return album, true
}

func (s *Server) handleUpdateAlbum(w http.ResponseWriter, r *http.Request) {
	album, ok := s.authenticateAlbumToken(w, r)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	var req updateAlbumRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Invalid JSON payload.")
		return
	}

	title := truncateRunes(strings.TrimSpace(req.Title), 100)
	if err := s.repo.UpdateAlbumTitle(r.Context(), album.ID, title); err != nil {
		s.logger.Error("update album title", "id", album.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to update album title.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"id":    album.ID,
		"title": title,
	})
}

func (s *Server) handleReorderAlbum(w http.ResponseWriter, r *http.Request) {
	album, ok := s.authenticateAlbumToken(w, r)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	var req reorderAlbumRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Invalid JSON payload.")
		return
	}
	if len(req.ImageIDs) == 0 || len(req.ImageIDs) > s.cfg.MaxAlbumImages {
		writeError(w, http.StatusBadRequest, "invalid_order", "Invalid image_ids list.")
		return
	}
	for _, imgID := range req.ImageIDs {
		if !isValidID(imgID) {
			writeError(w, http.StatusBadRequest, "invalid_order", "Invalid image ID in list.")
			return
		}
	}

	if err := s.repo.ReorderAlbumImages(r.Context(), album.ID, req.ImageIDs); err != nil {
		s.logger.Error("reorder album images", "id", album.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to reorder album images.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteAlbumImage(w http.ResponseWriter, r *http.Request) {
	album, ok := s.authenticateAlbumToken(w, r)
	if !ok {
		return
	}

	imageID := r.PathValue("image_id")
	if !isValidID(imageID) {
		writeError(w, http.StatusNotFound, "not_found", "Image not found in album.")
		return
	}

	img, err := s.repo.GetAlbumImageByID(r.Context(), album.ID, imageID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Image not found in album.")
		return
	}
	if err != nil {
		s.logger.Error("lookup album image for delete", "album_id", album.ID, "image_id", imageID, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to look up album image.")
		return
	}

	if err := s.store.Delete(r.Context(), img.StorageKey); err != nil {
		s.logger.Error("delete album image blob", "album_id", album.ID, "image_id", img.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "storage_error", "Failed to delete image file.")
		return
	}
	if img.ThumbKey != "" {
		if err := s.store.Delete(r.Context(), img.ThumbKey); err != nil {
			s.logger.Warn("delete album image thumb", "album_id", album.ID, "image_id", img.ID, "error", err)
		}
	}
	if err := s.repo.DeleteAlbumImageByID(r.Context(), album.ID, img.ID); err != nil {
		s.logger.Error("delete album image record", "album_id", album.ID, "image_id", img.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to delete image record.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteAlbum(w http.ResponseWriter, r *http.Request) {
	album, ok := s.authenticateAlbumToken(w, r)
	if !ok {
		return
	}

	images, err := s.repo.ListAlbumImages(r.Context(), album.ID, time.Unix(0, 0))
	if err != nil {
		s.logger.Error("list album images for delete", "id", album.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to list album images.")
		return
	}

	for _, img := range images {
		if err := s.store.Delete(r.Context(), img.StorageKey); err != nil {
			s.logger.Warn("delete album image blob", "album_id", album.ID, "image_id", img.ID, "error", err)
		}
		if img.ThumbKey != "" {
			if err := s.store.Delete(r.Context(), img.ThumbKey); err != nil {
				s.logger.Warn("delete album image thumb", "album_id", album.ID, "image_id", img.ID, "error", err)
			}
		}
		if err := s.repo.DeleteByID(r.Context(), img.ID); err != nil {
			s.logger.Warn("delete album image record", "album_id", album.ID, "image_id", img.ID, "error", err)
		}
	}

	if err := s.repo.DeleteAlbumByID(r.Context(), album.ID); err != nil {
		s.logger.Error("delete album record", "id", album.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to delete album.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleViewAlbum(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isValidID(id) {
		s.renderNotFound(w, r)
		return
	}

	now := s.nowFn()
	album, err := s.repo.GetActiveAlbumByID(r.Context(), id, now)
	if errors.Is(err, db.ErrNotFound) {
		s.renderNotFound(w, r)
		return
	}
	if err != nil {
		s.logger.Error("get album for view", "id", id, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	imgs, err := s.repo.ListAlbumImages(r.Context(), album.ID, now)
	if err != nil {
		s.logger.Error("list album images for view", "id", id, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	locale := resolvePageLocale(w, r)
	base := s.baseURL(r)
	albumURL := fmt.Sprintf("%s/a/%s", base, album.ID)

	items := make([]albumImageView, 0, len(imgs))
	var mdLines []string
	var totalBytes int64
	coverRaw := ""

	for i, rec := range imgs {
		viewURL := fmt.Sprintf("%s/i/%s", base, rec.ID)
		rawURL := fmt.Sprintf("%s/raw/%s.%s", base, rec.ID, rec.Ext)
		thumbURL := fmt.Sprintf("%s/thumb/%s.jpg", base, rec.ID)
		if i == 0 {
			coverRaw = rawURL
		}
		totalBytes += rec.SizeBytes
		mdLines = append(mdLines, fmt.Sprintf("![%s](%s)", rec.ID, rawURL))
		items = append(items, albumImageView{
			Index:     i,
			ID:        rec.ID,
			ViewURL:   viewURL,
			RawURL:    rawURL,
			ThumbURL:  thumbURL,
			Width:     rec.Width,
			Height:    rec.Height,
			SizeHuman: formatBytes(rec.SizeBytes),
			MimeType:  rec.MimeType,
		})
	}

	displayTitle := album.Title
	if displayTitle == "" {
		displayTitle = fmt.Sprintf(locale.T.AlbumUntitledFormat, album.ID)
	}

	imagesJSONBytes, _ := json.Marshal(items)
	data := albumViewData{
		baseViewData:   locale,
		ID:             album.ID,
		Title:          album.Title,
		DisplayTitle:   displayTitle,
		URL:            albumURL,
		CoverRawURL:    coverRaw,
		ImageCount:     len(items),
		MaxAlbumImages: s.cfg.MaxAlbumImages,
		MaxSizeBytes:   s.cfg.MaxUploadBytes,
		MaxSizeMB:      s.cfg.MaxUploadBytes / (1024 * 1024),
		MinDimension:   s.cfg.MinDimension,
		MaxPixels:      s.cfg.MaxPixels,
		MaxMP:          formatMegapixels(s.cfg.MaxPixels),
		TotalSizeHuman: formatBytes(totalBytes),
		CreatedAt:      album.CreatedAt.Format("2006-01-02 15:04 UTC"),
		ExpiresAt:      album.ExpiresAt.Format("2006-01-02 15:04 UTC"),
		ExpiresISO:     album.ExpiresAt.Format(time.RFC3339),
		AllMarkdown:    strings.Join(mdLines, "\n"),
		Images:         items,
		ImagesJSON:     template.JS(imagesJSONBytes),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, "album.html", data); err != nil {
		s.logger.Error("render album template", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	id, ext, ok := strings.Cut(filename, ".")
	if !ok || !isValidID(id) || ext != "jpg" {
		http.NotFound(w, r)
		return
	}

	now := s.nowFn()
	rec, err := s.repo.GetActiveByID(r.Context(), id, now)
	if errors.Is(err, db.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.logger.Error("get image for thumb", "id", id, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	etag := fmt.Sprintf(`"thumb-%s"`, rec.ID)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	key := rec.ThumbKey
	contentType := "image/jpeg"
	if key == "" {
		// Fallback for legacy images uploaded before thumbnail support.
		key = rec.StorageKey
		contentType = rec.MimeType
	}

	rc, err := s.store.Open(r.Context(), key)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && key != rec.StorageKey {
			rc, err = s.store.Open(r.Context(), rec.StorageKey)
			contentType = rec.MimeType
		}
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				http.NotFound(w, r)
				return
			}
			s.logger.Error("open thumb blob", "id", id, "error", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
	}
	defer rc.Close()

	remaining := int(rec.ExpiresAt.Sub(now).Seconds())
	if remaining < 0 {
		remaining = 0
	}
	cacheMaxAge := remaining
	if cacheMaxAge > 300 {
		cacheMaxAge = 300
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; sandbox")
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d, must-revalidate", cacheMaxAge))

	if _, err := io.Copy(w, rc); err != nil {
		s.logger.Debug("stream thumb response", "id", id, "error", err)
	}
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

// Unused import guard when i18n is referenced via locale.T.
var _ = i18n.LangZhHant
