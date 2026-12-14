package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pasteimg/internal/db"
	"pasteimg/internal/i18n"
	"pasteimg/internal/imageproc"
)

const base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

type uploadResponse struct {
	ID          string `json:"id"`
	AlbumID     string `json:"album_id,omitempty"`
	URL         string `json:"url"`
	RawURL      string `json:"raw_url"`
	ThumbURL    string `json:"thumb_url"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	SizeBytes   int64  `json:"size_bytes"`
	MimeType    string `json:"mime_type"`
	CreatedAt   string `json:"created_at"`
	ExpiresAt   string `json:"expires_at"`
	DeleteToken string `json:"delete_token"`
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	// Acquire upload/decode concurrency slot BEFORE buffering body to strictly bound heap usage.
	waitTimer := time.NewTimer(5 * time.Second)
	select {
	case s.decodeSem <- struct{}{}:
		waitTimer.Stop()
		defer func() { <-s.decodeSem }()
	case <-waitTimer.C:
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "server_busy", "Server is busy processing uploads. Please retry shortly.")
		return
	case <-r.Context().Done():
		waitTimer.Stop()
		return
	}

	// Allow slight overhead for multipart headers while capping total body size.
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes+256*1024)

	tooLargeMsg := fmt.Sprintf("Image exceeds the %s size limit.", formatBytes(s.cfg.MaxUploadBytes))

	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_multipart", "Invalid multipart form request.")
		return
	}

	var (
		raw          []byte
		hasFile      bool
		expiresInRaw string
		albumID      string
		rawOrder     string
	)

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", tooLargeMsg)
				return
			}
			writeError(w, http.StatusBadRequest, "invalid_multipart", "Invalid multipart form request.")
			return
		}

		name := part.FormName()
		switch name {
		case "file":
			if hasFile {
				_ = part.Close()
				continue
			}
			hasFile = true
			// Stream directly into a single buffer up to MaxUploadBytes+1 (avoids ParseMultipartForm double buffering).
			data, readErr := io.ReadAll(io.LimitReader(part, s.cfg.MaxUploadBytes+1))
			_ = part.Close()
			if readErr != nil {
				var maxBytesErr *http.MaxBytesError
				if errors.As(readErr, &maxBytesErr) {
					writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", tooLargeMsg)
					return
				}
				writeError(w, http.StatusBadRequest, "read_failed", "Failed to read uploaded file.")
				return
			}
			if int64(len(data)) > s.cfg.MaxUploadBytes {
				writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", tooLargeMsg)
				return
			}
			raw = data
		case "expires_in":
			b, _ := io.ReadAll(io.LimitReader(part, 128))
			_ = part.Close()
			expiresInRaw = string(b)
		case "album_id":
			b, _ := io.ReadAll(io.LimitReader(part, 128))
			_ = part.Close()
			albumID = strings.TrimSpace(string(b))
		case "sort_order":
			b, _ := io.ReadAll(io.LimitReader(part, 32))
			_ = part.Close()
			rawOrder = strings.TrimSpace(string(b))
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 64*1024))
			_ = part.Close()
		}
	}

	ttl, err := parseTTL(expiresInRaw, s.cfg.DefaultTTL, s.cfg.MaxTTL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ttl", err.Error())
		return
	}

	if !hasFile {
		writeError(w, http.StatusBadRequest, "missing_file", "Form field 'file' is required.")
		return
	}

	msgs := i18n.Get(i18n.Detect(r))
	processed, err := s.validator.Process(raw)
	raw = nil // Release raw upload buffer immediately after processing.
	if err != nil {
		switch {
		case errors.Is(err, imageproc.ErrTooLarge):
			writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", tooLargeMsg)
		case errors.Is(err, imageproc.ErrEmptyFile):
			writeError(w, http.StatusBadRequest, "invalid_image", msgs.ErrEmptyFile)
		case errors.Is(err, imageproc.ErrUnsupportedFormat):
			writeError(w, http.StatusBadRequest, "invalid_image", msgs.ErrUnsupportedFormat)
		case errors.Is(err, imageproc.ErrDimensionsTooSmall):
			writeError(w, http.StatusBadRequest, "invalid_image", err.Error())
		case errors.Is(err, imageproc.ErrTooManyPixels):
			writeError(w, http.StatusBadRequest, "invalid_image", fmt.Sprintf(msgs.ErrTooManyPixelsServer, formatMegapixels(s.cfg.MaxPixels)))
		case errors.Is(err, imageproc.ErrTooManyGIFFrames):
			writeError(w, http.StatusBadRequest, "invalid_image", msgs.ErrTooManyGIFFramesServer)
		case errors.Is(err, imageproc.ErrCorruptImage):
			writeError(w, http.StatusBadRequest, "invalid_image", msgs.ErrImageUnreadable)
		default:
			s.logger.Error("image processing error", "error", err)
			writeError(w, http.StatusInternalServerError, "processing_error", "Failed to process image.")
		}
		return
	}

	now := s.nowFn().UTC()
	expiresAt := now.Add(ttl)

	sortOrder := 0
	if rawOrder != "" {
		if parsed, err := strconv.Atoi(rawOrder); err == nil && parsed >= 0 {
			sortOrder = parsed
		}
	}
	if albumID != "" {
		if !isValidID(albumID) {
			writeError(w, http.StatusNotFound, "album_not_found", "Album not found.")
			return
		}
		albumToken := strings.TrimSpace(r.Header.Get("X-Album-Token"))
		if albumToken == "" {
			writeError(w, http.StatusUnauthorized, "missing_album_token", "X-Album-Token header is required.")
			return
		}
		album, err := s.repo.GetActiveAlbumByID(r.Context(), albumID, now)
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "album_not_found", "Album not found or already expired.")
			return
		}
		if err != nil {
			s.logger.Error("lookup album for upload", "album_id", albumID, "error", err)
			writeError(w, http.StatusInternalServerError, "db_error", "Failed to look up album.")
			return
		}
		if subtle.ConstantTimeCompare([]byte(hashToken(albumToken)), []byte(album.DeleteTokenHash)) != 1 {
			writeError(w, http.StatusForbidden, "invalid_album_token", "Invalid album token.")
			return
		}
		count, err := s.repo.CountAlbumImages(r.Context(), album.ID)
		if err != nil {
			s.logger.Error("count album images", "album_id", albumID, "error", err)
			writeError(w, http.StatusInternalServerError, "db_error", "Failed to verify album capacity.")
			return
		}
		if count >= s.cfg.MaxAlbumImages {
			writeError(w, http.StatusBadRequest, "album_full", fmt.Sprintf(msgs.ErrAlbumFullServer, s.cfg.MaxAlbumImages))
			return
		}
		expiresAt = album.ExpiresAt
	}

	if s.cfg.MaxStorageBytes > 0 {
		usedBytes, err := s.repo.TotalActiveBytes(r.Context(), now)
		if err != nil {
			s.logger.Error("check storage quota", "error", err)
			writeError(w, http.StatusInternalServerError, "db_error", "Failed to check storage quota.")
			return
		}
		if usedBytes+int64(len(processed.Data)) > s.cfg.MaxStorageBytes {
			writeError(w, http.StatusInsufficientStorage, "storage_quota_exceeded", msgs.ErrStorageQuotaExceeded)
			return
		}
	}

	deleteToken, err := generateHexToken(32)
	if err != nil {
		s.logger.Error("generate delete token", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Failed to generate token.")
		return
	}

	var rec db.ImageRecord
	var saved bool
	for attempt := 0; attempt < 5; attempt++ {
		id, err := generateBase62ID(8)
		if err != nil {
			s.logger.Error("generate image id", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Failed to generate image ID.")
			return
		}
		storageKey := s.store.KeyFor(id, processed.Ext)
		if err := s.store.Save(r.Context(), storageKey, processed.Data); err != nil {
			s.logger.Error("save image blob", "error", err)
			writeError(w, http.StatusInternalServerError, "storage_error", "Failed to store image.")
			return
		}

		thumbKey := ""
		if len(processed.ThumbData) > 0 {
			tk := s.store.ThumbKeyFor(id)
			if err := s.store.Save(r.Context(), tk, processed.ThumbData); err != nil {
				s.logger.Warn("save thumbnail blob failed", "id", id, "error", err)
			} else {
				thumbKey = tk
			}
		}

		rec = db.ImageRecord{
			ID:              id,
			Ext:             processed.Ext,
			MimeType:        processed.MimeType,
			SizeBytes:       int64(len(processed.Data)),
			Width:           processed.Width,
			Height:          processed.Height,
			StorageKey:      storageKey,
			ThumbKey:        thumbKey,
			AlbumID:         albumID,
			SortOrder:       sortOrder,
			DeleteTokenHash: hashToken(deleteToken),
			CreatedAt:       now,
			ExpiresAt:       expiresAt,
		}

		if err := s.repo.CreateImageWithQuotas(r.Context(), rec, s.cfg.MaxAlbumImages, s.cfg.MaxStorageBytes, now); err != nil {
			_ = s.store.Delete(r.Context(), storageKey)
			if thumbKey != "" {
				_ = s.store.Delete(r.Context(), thumbKey)
			}
			if errors.Is(err, db.ErrNotFound) {
				writeError(w, http.StatusNotFound, "album_not_found", "Album not found or already expired.")
				return
			}
			if errors.Is(err, db.ErrAlbumFull) {
				writeError(w, http.StatusBadRequest, "album_full", fmt.Sprintf(msgs.ErrAlbumFullServer, s.cfg.MaxAlbumImages))
				return
			}
			if errors.Is(err, db.ErrStorageQuotaExceeded) {
				writeError(w, http.StatusInsufficientStorage, "storage_quota_exceeded", msgs.ErrStorageQuotaExceeded)
				return
			}
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				continue
			}
			s.logger.Error("create image record", "error", err)
			writeError(w, http.StatusInternalServerError, "db_error", "Failed to save image metadata.")
			return
		}
		saved = true
		break
	}

	if !saved {
		writeError(w, http.StatusInternalServerError, "id_collision", "Failed to allocate unique image ID.")
		return
	}

	base := s.baseURL(r)
	writeJSON(w, http.StatusCreated, uploadResponse{
		ID:          rec.ID,
		AlbumID:     rec.AlbumID,
		URL:         fmt.Sprintf("%s/i/%s", base, rec.ID),
		RawURL:      fmt.Sprintf("%s/raw/%s.%s", base, rec.ID, rec.Ext),
		ThumbURL:    fmt.Sprintf("%s/thumb/%s.jpg", base, rec.ID),
		Width:       rec.Width,
		Height:      rec.Height,
		SizeBytes:   rec.SizeBytes,
		MimeType:    rec.MimeType,
		CreatedAt:   rec.CreatedAt.Format(time.RFC3339),
		ExpiresAt:   rec.ExpiresAt.Format(time.RFC3339),
		DeleteToken: deleteToken,
	})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isValidID(id) {
		writeError(w, http.StatusNotFound, "not_found", "Image not found.")
		return
	}

	token := strings.TrimSpace(r.Header.Get("X-Delete-Token"))
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing_token", "X-Delete-Token header is required.")
		return
	}

	rec, err := s.repo.GetActiveByID(r.Context(), id, s.nowFn())
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Image not found or already expired.")
		return
	}
	if err != nil {
		s.logger.Error("lookup image for delete", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to look up image.")
		return
	}

	providedHash := hashToken(token)
	if subtle.ConstantTimeCompare([]byte(providedHash), []byte(rec.DeleteTokenHash)) != 1 {
		writeError(w, http.StatusForbidden, "invalid_token", "Invalid delete token.")
		return
	}

	if err := s.store.Delete(r.Context(), rec.StorageKey); err != nil {
		s.logger.Error("delete image blob", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "storage_error", "Failed to delete image file.")
		return
	}
	if rec.ThumbKey != "" {
		if err := s.store.Delete(r.Context(), rec.ThumbKey); err != nil {
			s.logger.Warn("delete image thumb", "id", id, "error", err)
		}
	}
	if err := s.repo.DeleteByID(r.Context(), rec.ID); err != nil {
		s.logger.Error("delete image record", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "db_error", "Failed to delete image record.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parseTTL(raw string, defaultTTL, maxTTL time.Duration) (time.Duration, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return defaultTTL, nil
	}

	var d time.Duration
	if strings.HasSuffix(raw, "d") {
		daysStr := strings.TrimSuffix(raw, "d")
		days, err := strconv.Atoi(daysStr)
		if err != nil || days <= 0 {
			return 0, fmt.Errorf("invalid expires_in value %q", raw)
		}
		d = time.Duration(days) * 24 * time.Hour
	} else {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return 0, fmt.Errorf("invalid expires_in value %q (examples: 1h, 24h, 7d, 30d)", raw)
		}
		d = parsed
	}

	if d <= 0 {
		return 0, errors.New("expires_in must be greater than 0")
	}
	if d > maxTTL {
		return 0, fmt.Errorf("expires_in cannot exceed %d days", int(maxTTL.Hours()/24))
	}
	return d, nil
}

func generateBase62ID(length int) (string, error) {
	maxIdx := big.NewInt(int64(len(base62Alphabet)))
	out := make([]byte, length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			return "", err
		}
		out[i] = base62Alphabet[n.Int64()]
	}
	return string(out), nil
}

func generateHexToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func isValidID(id string) bool {
	if len(id) < 6 || len(id) > 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
			return false
		}
	}
	return true
}
