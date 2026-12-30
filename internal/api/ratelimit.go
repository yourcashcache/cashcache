package api

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type rateBucket struct {
	count   int
	resetAt time.Time
}

// rateLimiter is a bounded-memory, thread-safe fixed-window rate limiter.
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]rateBucket
	limit   int
	window  time.Duration
	maxKeys int
	lastGC  time.Time
}

func newRateLimiter(limit int, window time.Duration, maxKeys int) *rateLimiter {
	if maxKeys <= 0 {
		maxKeys = 4096
	}
	return &rateLimiter{
		buckets: make(map[string]rateBucket),
		limit:   limit,
		window:  window,
		maxKeys: maxKeys,
	}
}

// Allow consumes one token for key and reports whether the request is permitted.
func (rl *rateLimiter) Allow(key string) bool {
	if rl == nil || rl.limit <= 0 {
		return true
	}
	now := time.Now().UTC()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if now.Sub(rl.lastGC) >= rl.window || len(rl.buckets) >= rl.maxKeys {
		for k, b := range rl.buckets {
			if now.After(b.resetAt) {
				delete(rl.buckets, k)
			}
		}
		rl.lastGC = now
	}

	b, ok := rl.buckets[key]
	if !ok || now.After(b.resetAt) {
		if !ok && len(rl.buckets) >= rl.maxKeys {
			// Evict one entry to stay strictly bounded under key-flooding attacks.
			for k := range rl.buckets {
				delete(rl.buckets, k)
				break
			}
		}
		rl.buckets[key] = rateBucket{count: 1, resetAt: now.Add(rl.window)}
		return true
	}
	if b.count >= rl.limit {
		return false
	}
	b.count++
	rl.buckets[key] = b
	return true
}

func clientIPFromRequest(r *http.Request) string {
	host := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		return strings.Trim(h, "[]")
	}
	return strings.Trim(host, "[]")
}

func isAddrInPrefixes(addr netip.Addr, prefixes []netip.Prefix) bool {
	addr = addr.Unmap()
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// TrustedProxyRealIP replaces r.RemoteAddr with the rightmost untrusted hop in X-Forwarded-For
// ONLY when the direct TCP peer belongs to trustedCIDRs.
func TrustedProxyRealIP(trustedCIDRs []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(trustedCIDRs) > 0 {
				rawPeer := clientIPFromRequest(r)
				if peer, err := netip.ParseAddr(rawPeer); err == nil && isAddrInPrefixes(peer, trustedCIDRs) {
					if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
						parts := strings.Split(xff, ",")
						for i := len(parts) - 1; i >= 0; i-- {
							hopStr := strings.Trim(strings.TrimSpace(parts[i]), "[]")
							hop, hErr := netip.ParseAddr(hopStr)
							if hErr != nil {
								break
							}
							hop = hop.Unmap()
							if !isAddrInPrefixes(hop, trustedCIDRs) {
								r.RemoteAddr = hop.String()
								break
							}
							if i == 0 {
								r.RemoteAddr = hop.String()
							}
						}
					} else if xri := strings.Trim(strings.TrimSpace(r.Header.Get("X-Real-IP")), "[]"); xri != "" {
						if addr, aErr := netip.ParseAddr(xri); aErr == nil {
							r.RemoteAddr = addr.Unmap().String()
						}
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) auditLog(r *http.Request, event string, attrs ...any) {
	if s.logger == nil {
		return
	}
	base := []any{
		"audit_event", event,
		"client_ip", clientIPFromRequest(r),
		"path", r.URL.Path,
	}
	base = append(base, attrs...)
	s.logger.Info("security audit", base...)
}
