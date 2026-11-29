package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	t.Run("ignores proxy headers when trustProxy is false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/images", nil)
		req.RemoteAddr = "198.51.100.10:54321"
		req.Header.Set("CF-Connecting-IP", "203.0.113.5")
		req.Header.Set("X-Real-IP", "203.0.113.6")
		req.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.7")

		if got := ClientIP(req, false); got != "198.51.100.10" {
			t.Fatalf("expected remote addr IP, got %q", got)
		}
	})

	t.Run("prefers CF-Connecting-IP over X-Real-IP and X-Forwarded-For", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/images", nil)
		req.RemoteAddr = "172.16.0.2:1234"
		req.Header.Set("CF-Connecting-IP", "203.0.113.5")
		req.Header.Set("X-Real-IP", "203.0.113.6")
		req.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.7")

		if got := ClientIP(req, true); got != "203.0.113.5" {
			t.Fatalf("expected CF-Connecting-IP, got %q", got)
		}
	})

	t.Run("uses rightmost X-Forwarded-For to ignore client-prepended spoofed IP", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/images", nil)
		req.RemoteAddr = "172.16.0.2:1234"
		req.Header.Set("X-Forwarded-For", "9.9.9.9, 203.0.113.99")

		if got := ClientIP(req, true); got != "203.0.113.99" {
			t.Fatalf("expected rightmost X-Forwarded-For IP, got %q", got)
		}
	})
}

func TestRateLimiter_BoundedBuckets(t *testing.T) {
	rl := NewRateLimiter(10, 2, false)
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
