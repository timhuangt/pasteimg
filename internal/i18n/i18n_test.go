package i18n

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestDetect(t *testing.T) {
	t.Run("default fallback is zh-Hant", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if got := Detect(req); got != LangZhHant {
			t.Fatalf("expected %q, got %q", LangZhHant, got)
		}
	})

	t.Run("Accept-Language picks highest quality supported locale", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", "fr-FR,fr;q=0.9,ja-JP;q=0.8,en-US;q=0.7")
		if got := Detect(req); got != LangJa {
			t.Fatalf("expected %q, got %q", LangJa, got)
		}
	})

	t.Run("Accept-Language English", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		if got := Detect(req); got != LangEn {
			t.Fatalf("expected %q, got %q", LangEn, got)
		}
	})

	t.Run("cookie overrides Accept-Language", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", "en-US")
		req.AddCookie(&http.Cookie{Name: CookieName, Value: "ja"})
		if got := Detect(req); got != LangJa {
			t.Fatalf("expected %q, got %q", LangJa, got)
		}
	})

	t.Run("query param overrides cookie and Accept-Language", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/?lang=en", nil)
		req.Header.Set("Accept-Language", "zh-TW")
		req.AddCookie(&http.Cookie{Name: CookieName, Value: "ja"})
		if got := Detect(req); got != LangEn {
			t.Fatalf("expected %q, got %q", LangEn, got)
		}
	})
}

func TestCatalogCompleteness(t *testing.T) {
	for _, opt := range SupportedLocales {
		m := Get(opt.Code)
		if m.LangCode != opt.Code {
			t.Fatalf("catalog %q has mismatched LangCode %q", opt.Code, m.LangCode)
		}
		v := reflect.ValueOf(m)
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			name := typ.Field(i).Name
			if name == "DropSubSuffix" {
				continue // intentionally optional suffix
			}
			if v.Field(i).String() == "" {
				t.Errorf("locale %q missing translation for field %s", opt.Code, name)
			}
		}
	}
}
