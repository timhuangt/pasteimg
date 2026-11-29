package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"html/template"
	"io/fs"
	"sort"
	"sync"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static/*
var staticFiles embed.FS

var (
	assetVerOnce sync.Once
	assetVer     string
)

// ParseTemplates loads all embedded HTML templates.
func ParseTemplates() (*template.Template, error) {
	return template.ParseFS(templateFiles, "templates/*.html")
}

// StaticFS returns the embedded static assets filesystem rooted at static/.
func StaticFS() (fs.FS, error) {
	return fs.Sub(staticFiles, "static")
}

// AssetVersion returns a deterministic short content hash of all embedded static assets
// for cache-busting query parameters (e.g. /static/app.js?v=<hash>).
func AssetVersion() string {
	assetVerOnce.Do(func() {
		h := sha256.New()
		entries, err := fs.ReadDir(staticFiles, "static")
		if err != nil {
			assetVer = "1"
			return
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Name() < entries[j].Name()
		})
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			_, _ = h.Write([]byte(entry.Name()))
			if data, err := staticFiles.ReadFile("static/" + entry.Name()); err == nil {
				_, _ = h.Write(data)
			}
		}
		assetVer = hex.EncodeToString(h.Sum(nil))[:10]
	})
	return assetVer
}
