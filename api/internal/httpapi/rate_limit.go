package httpapi

import (
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

type rateWindow struct {
	startedAt time.Time
	requests  int
}

type fixedWindowLimiter struct {
	mu          sync.Mutex
	entries     map[string]rateWindow
	limit       int
	window      time.Duration
	maxEntries  int
	lastCleanup time.Time
}

func newFixedWindowLimiter(limit int, window time.Duration, maxEntries int) *fixedWindowLimiter {
	return &fixedWindowLimiter{
		entries:    make(map[string]rateWindow),
		limit:      limit,
		window:     window,
		maxEntries: maxEntries,
	}
}

func (limiter *fixedWindowLimiter) allow(key string, now time.Time) bool {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	if now.Sub(limiter.lastCleanup) >= limiter.window {
		for existingKey, entry := range limiter.entries {
			if now.Sub(entry.startedAt) >= limiter.window {
				delete(limiter.entries, existingKey)
			}
		}
		limiter.lastCleanup = now
	}
	entry, exists := limiter.entries[key]
	if !exists {
		if len(limiter.entries) >= limiter.maxEntries {
			return false
		}
		entry = rateWindow{startedAt: now}
	} else if now.Sub(entry.startedAt) >= limiter.window {
		entry = rateWindow{startedAt: now}
	}
	if entry.requests >= limiter.limit {
		return false
	}
	entry.requests++
	limiter.entries[key] = entry
	return true
}

func (limiter *fixedWindowLimiter) middleware(scope string, logger *slog.Logger, trustedProxies []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientKey := clientAddressKey(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), trustedProxies)
			if !limiter.allow(scope+":"+clientKey, time.Now()) {
				w.Header().Set("Retry-After", strconvDurationSeconds(limiter.window))
				logger.WarnContext(r.Context(), "rate_limit_rejected",
					"request_id", middleware.GetReqID(r.Context()),
					"scope", scope,
				)
				writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again shortly.", middleware.GetReqID(r.Context()))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func clientAddressKey(remoteAddress, forwardedFor string, trustedProxies []*net.IPNet) string {
	remoteHost := remoteAddressKey(remoteAddress)
	current := net.ParseIP(remoteHost)
	if current == nil || !isTrustedProxy(current, trustedProxies) {
		return remoteHost
	}

	parts := strings.Split(forwardedFor, ",")
	forwarded := make([]net.IP, len(parts))
	for index, part := range parts {
		forwarded[index] = net.ParseIP(strings.TrimSpace(part))
		if forwarded[index] == nil {
			return remoteHost
		}
	}
	for index := len(forwarded) - 1; index >= 0; index-- {
		if !isTrustedProxy(current, trustedProxies) {
			break
		}
		current = forwarded[index]
	}
	return current.String()
}

func isTrustedProxy(address net.IP, trustedProxies []*net.IPNet) bool {
	for _, network := range trustedProxies {
		if network.Contains(address) {
			return true
		}
	}
	return false
}

func remoteAddressKey(remoteAddress string) string {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err == nil {
		return host
	}
	return strings.TrimSpace(remoteAddress)
}

func strconvDurationSeconds(duration time.Duration) string {
	seconds := int(duration.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	return strconv.Itoa(seconds)
}
