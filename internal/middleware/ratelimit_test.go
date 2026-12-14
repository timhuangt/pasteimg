package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	t.Run("ignores all proxy headers when trustProxy is false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/images", nil)
		req.RemoteAddr = "198.51.100.10:54321"
		req.Header.Set("CF-Connecting-IP", "203.0.113.5")
		req.Header.Set("X-Real-IP", "203.0.113.6")
		req.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.7")

		if got := ClientIP(req, false, "cf-connecting-ip"); got != "198.51.100.10" {
			t.Fatalf("expected remote addr IP, got %q", got)
		}
	})

	t.Run("cf-connecting-ip trusts only CF-Connecting-IP", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/images", nil)
		req.RemoteAddr = "172.16.0.2:1234"
		req.Header.Set("CF-Connecting-IP", "203.0.113.5")
		req.Header.Set("X-Real-IP", "203.0.113.6")
		req.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.7")

		if got := ClientIP(req, true, "cf-connecting-ip"); got != "203.0.113.5" {
			t.Fatalf("expected CF-Connecting-IP, got %q", got)
		}
	})

	t.Run("x-real-ip ignores spoofed CF-Connecting-IP", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/images", nil)
		req.RemoteAddr = "172.16.0.2:1234"
		req.Header.Set("CF-Connecting-IP", "1.2.3.4")
		req.Header.Set("X-Real-IP", "203.0.113.6")

		if got := ClientIP(req, true, "x-real-ip"); got != "203.0.113.6" {
			t.Fatalf("expected X-Real-IP, got %q", got)
		}
	})

	t.Run("x-forwarded-for uses rightmost entry and ignores spoofed CF-Connecting-IP", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/images", nil)
		req.RemoteAddr = "172.16.0.2:1234"
		req.Header.Set("CF-Connecting-IP", "1.2.3.4")
		req.Header.Set("X-Forwarded-For", "9.9.9.9, 203.0.113.99")

		if got := ClientIP(req, true, "x-forwarded-for"); got != "203.0.113.99" {
			t.Fatalf("expected rightmost X-Forwarded-For IP, got %q", got)
		}
	})

	t.Run("none keeps RemoteAddr even when trustProxy is true", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/images", nil)
		req.RemoteAddr = "198.51.100.10:54321"
		req.Header.Set("CF-Connecting-IP", "203.0.113.5")
		req.Header.Set("X-Real-IP", "203.0.113.6")
		req.Header.Set("X-Forwarded-For", "203.0.113.7")

		if got := ClientIP(req, true, "none"); got != "198.51.100.10" {
			t.Fatalf("expected RemoteAddr, got %q", got)
		}
	})
}

func TestRateLimiter_BoundedBuckets(t *testing.T) {
	rl := NewRateLimiter(10, 2, false, "none")
	rl.maxBuckets = 50

	for i := 0; i < 200; i++ {
		rl.Allow(fmt.Sprintf("10.0.0.%d", i))
	}

	rl.mu.Lock()
	count := len(rl.buckets)
	rl.mu.Unlock()

	if count > 50 {
		t.Fatalf("expected buckets map to be capped at 50, got %d", count)
	}
}
