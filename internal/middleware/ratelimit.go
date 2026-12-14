package middleware

import (
	"context"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type bucket struct {
	tokens   float64
	lastSeen time.Time
}

const defaultMaxBuckets = 50000

// RateLimiter implements a per-IP token bucket limiter with bounded memory.
type RateLimiter struct {
	mu              sync.Mutex
	buckets         map[string]*bucket
	ratePerSec      float64
	burst           float64
	maxBuckets      int
	trustProxy      bool
	trustedIPHeader string
	nowFn           func() time.Time
}

// NewRateLimiter creates a per-IP rate limiter.
// If perMinute <= 0, rate limiting is disabled (all requests allowed).
// trustedIPHeader selects which single proxy header to trust when trustProxy is true
// ("cf-connecting-ip", "x-real-ip", "x-forwarded-for", or "none").
func NewRateLimiter(perMinute, burst int, trustProxy bool, trustedIPHeader string) *RateLimiter {
	if burst < 1 {
		burst = 1
	}
	header := strings.ToLower(strings.TrimSpace(trustedIPHeader))
	if header == "" {
		header = "x-forwarded-for"
	}
	return &RateLimiter{
		buckets:         make(map[string]*bucket),
		ratePerSec:      float64(perMinute) / 60.0,
		burst:           float64(burst),
		maxBuckets:      defaultMaxBuckets,
		trustProxy:      trustProxy,
		trustedIPHeader: header,
		nowFn:           time.Now,
	}
}

// StartEviction periodically removes stale IP entries until ctx is canceled.
func (rl *RateLimiter) StartEviction(ctx context.Context, interval, maxIdle time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rl.evict(maxIdle)
		}
	}
}

func (rl *RateLimiter) evict(maxIdle time.Duration) {
	now := rl.nowFn()
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.evictLocked(now, maxIdle)
}

func (rl *RateLimiter) evictLocked(now time.Time, maxIdle time.Duration) {
	for ip, b := range rl.buckets {
		if now.Sub(b.lastSeen) > maxIdle {
			delete(rl.buckets, ip)
		}
	}
}

// Allow reports whether a request from ip is permitted, and returns retry-after seconds if denied.
func (rl *RateLimiter) Allow(ip string) (bool, int) {
	if rl.ratePerSec <= 0 {
		return true, 0
	}

	now := rl.nowFn()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.buckets[ip]
	if !ok {
		if rl.maxBuckets > 0 && len(rl.buckets) >= rl.maxBuckets {
			rl.evictLocked(now, 5*time.Minute)
			// If still at capacity under an IP-flood attack, drop stale entries until under limit.
			for k := range rl.buckets {
				if len(rl.buckets) < rl.maxBuckets {
					break
				}
				delete(rl.buckets, k)
			}
		}
		rl.buckets[ip] = &bucket{
			tokens:   rl.burst - 1,
			lastSeen: now,
		}
		return true, 0
	}

	elapsed := now.Sub(b.lastSeen).Seconds()
	if elapsed > 0 {
		b.tokens = math.Min(rl.burst, b.tokens+elapsed*rl.ratePerSec)
		b.lastSeen = now
	}

	if b.tokens >= 1 {
		b.tokens -= 1
		return true, 0
	}

	missing := 1 - b.tokens
	retryAfter := int(math.Ceil(missing / rl.ratePerSec))
	if retryAfter < 1 {
		retryAfter = 1
	}
	return false, retryAfter
}

// Wrap wraps an http.HandlerFunc with IP rate limiting.
func (rl *RateLimiter) Wrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := ClientIP(r, rl.trustProxy, rl.trustedIPHeader)
		if ok, retryAfter := rl.Allow(ip); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error":   "rate_limited",
				"message": "Too many uploads. Please wait a moment and try again.",
			})
			return
		}
		next(w, r)
	}
}

// ClientIP extracts the client IP address from the request.
// When trustProxy is false, all proxy headers are ignored and RemoteAddr is used.
// When trustProxy is true, only the single configured trustedIPHeader is consulted
// ("cf-connecting-ip", "x-real-ip", "x-forwarded-for", or "none") to prevent header spoofing.
func ClientIP(r *http.Request, trustProxy bool, trustedIPHeader string) string {
	if trustProxy {
		switch strings.ToLower(strings.TrimSpace(trustedIPHeader)) {
		case "cf-connecting-ip":
			if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
				return cfIP
			}
		case "x-real-ip":
			if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
				return xri
			}
		case "x-forwarded-for", "":
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				parts := strings.Split(xff, ",")
				for i := len(parts) - 1; i >= 0; i-- {
					if ip := strings.TrimSpace(parts[i]); ip != "" {
						return ip
					}
				}
			}
		case "none":
			// Fall through to RemoteAddr.
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// SecurityHeaders attaches baseline HTTP security headers to all responses.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
