package handler

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"pasteimg/internal/db"
	"pasteimg/internal/i18n"
	"pasteimg/internal/version"
	"pasteimg/web"
)

type baseViewData struct {
	Lang     string
	Locales  []i18n.LocaleOption
	T        i18n.Messages
	TJSON    template.JS
	AssetVer string
	Version  string
}

type indexViewData struct {
	baseViewData
	MaxSizeBytes   int64
	MaxSizeMB      int64
	MinDimension   int
	MaxPixels      int64
	MaxMP          string
	MaxAlbumImages int
	DefaultDays    int
	MaxDays        int
	BadgeText      string
	DropHintText   string
}

type imageViewData struct {
	baseViewData
	ID         string
	URL        string
	RawURL     string
	Markdown   string
	Width      int
	Height     int
	SizeHuman  string
	MimeType   string
	CreatedAt  string
	ExpiresAt  string
	ExpiresISO string
}

func resolvePageLocale(w http.ResponseWriter, r *http.Request) baseViewData {
	lang := i18n.Detect(r)
	if q := r.URL.Query().Get("lang"); q != "" {
		if normalized, ok := i18n.Normalize(q); ok {
			http.SetCookie(w, &http.Cookie{
				Name:     i18n.CookieName,
				Value:    normalized,
				Path:     "/",
				MaxAge:   365 * 24 * 60 * 60,
				SameSite: http.SameSiteLaxMode,
			})
		}
	}
	w.Header().Add("Vary", "Accept-Language, Cookie")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
	msgs := i18n.Get(lang)
	return baseViewData{
		Lang:     lang,
		Locales:  i18n.SupportedLocales,
		T:        msgs,
		TJSON:    msgs.JSON(),
		AssetVer: web.AssetVersion(),
		Version:  version.Version,
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	base := resolvePageLocale(w, r)
	maxMB := s.cfg.MaxUploadBytes / (1024 * 1024)
	minDim := s.cfg.MinDimension
	maxMP := formatMegapixels(s.cfg.MaxPixels)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data := indexViewData{
		baseViewData:   base,
		MaxSizeBytes:   s.cfg.MaxUploadBytes,
		MaxSizeMB:      maxMB,
		MinDimension:   minDim,
		MaxPixels:      s.cfg.MaxPixels,
		MaxMP:          maxMP,
		MaxAlbumImages: s.cfg.MaxAlbumImages,
		DefaultDays:    int(s.cfg.DefaultTTL.Hours() / 24),
		MaxDays:        int(s.cfg.MaxTTL.Hours() / 24),
		BadgeText:      fmt.Sprintf(base.T.BadgeFormat, maxMB, minDim, minDim),
		DropHintText:   fmt.Sprintf(base.T.DropHintFormat, maxMB, minDim, minDim, maxMP),
	}
	if err := s.templates.ExecuteTemplate(w, "index.html", data); err != nil {
		s.logger.Error("render index template", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func (s *Server) handleView(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isValidID(id) {
		s.renderNotFound(w, r)
		return
	}

	rec, err := s.repo.GetActiveByID(r.Context(), id, s.nowFn())
	if errors.Is(err, db.ErrNotFound) {
		s.renderNotFound(w, r)
		return
	}
	if err != nil {
		s.logger.Error("get image for view", "id", id, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	locale := resolvePageLocale(w, r)
	base := s.baseURL(r)
	viewURL := fmt.Sprintf("%s/i/%s", base, rec.ID)
	rawURL := fmt.Sprintf("%s/raw/%s.%s", base, rec.ID, rec.Ext)

	data := imageViewData{
		baseViewData: locale,
		ID:           rec.ID,
		URL:          viewURL,
		RawURL:       rawURL,
		Markdown:     fmt.Sprintf("![%s](%s)", rec.ID, rawURL),
		Width:        rec.Width,
		Height:       rec.Height,
		SizeHuman:    formatBytes(rec.SizeBytes),
		MimeType:     rec.MimeType,
		CreatedAt:    rec.CreatedAt.Format("2006-01-02 15:04 UTC"),
		ExpiresAt:    rec.ExpiresAt.Format("2006-01-02 15:04 UTC"),
		ExpiresISO:   rec.ExpiresAt.Format(time.RFC3339),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, "view.html", data); err != nil {
		s.logger.Error("render view template", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func (s *Server) handleRaw(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	id, ext, ok := strings.Cut(filename, ".")
	if !ok || !isValidID(id) || ext == "" {
		http.NotFound(w, r)
		return
	}

	now := s.nowFn()
	rec, err := s.repo.GetActiveByID(r.Context(), id, now)
	if errors.Is(err, db.ErrNotFound) || rec.Ext != ext {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.logger.Error("get image for raw", "id", id, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	etag := fmt.Sprintf(`"%s"`, rec.ID)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	rc, err := s.store.Open(r.Context(), rec.StorageKey)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		s.logger.Error("open image blob", "id", id, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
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

	w.Header().Set("Content-Type", rec.MimeType)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; sandbox")
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d, must-revalidate", cacheMaxAge))
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", rec.ID+"."+rec.Ext))

	if _, err := io.Copy(w, rc); err != nil {
		s.logger.Debug("stream image response", "id", id, "error", err)
	}
}

func (s *Server) renderNotFound(w http.ResponseWriter, r *http.Request) {
	locale := resolvePageLocale(w, r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	if err := s.templates.ExecuteTemplate(w, "notfound.html", locale); err != nil {
		_, _ = w.Write([]byte("404 - Image not found or expired"))
	}
}

func formatBytes(b int64) string {
	switch {
	case b >= 1024*1024:
		return fmt.Sprintf("%.2f MB", float64(b)/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatMegapixels(pixels int64) string {
	if pixels <= 0 {
		return "0"
	}
	if pixels%1_000_000 == 0 {
		return fmt.Sprintf("%d", pixels/1_000_000)
	}
	return fmt.Sprintf("%.1f", float64(pixels)/1_000_000.0)
}
