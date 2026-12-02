package httpserver

import (
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxAPIKeyBytes = 1024

func constantTimeAPIKeyMatch(candidate, configured string) bool {
	if len(candidate) == 0 || len(candidate) > maxAPIKeyBytes ||
		len(configured) == 0 || len(configured) > maxAPIKeyBytes {
		return false
	}

	var candidateBytes [maxAPIKeyBytes + 2]byte
	var configuredBytes [maxAPIKeyBytes + 2]byte
	binary.BigEndian.PutUint16(candidateBytes[:2], uint16(len(candidate)))
	binary.BigEndian.PutUint16(configuredBytes[:2], uint16(len(configured)))
	copy(candidateBytes[2:], candidate)
	copy(configuredBytes[2:], configured)

	// API keys are high-entropy bearer secrets, not user passwords. Compare
	// fixed-size representations directly rather than using a password hash.
	match := 0
	subtle.WithDataIndependentTiming(func() {
		match = subtle.ConstantTimeCompare(candidateBytes[:], configuredBytes[:])
	})
	return match == 1
}

type ipRateWindow struct {
	count   int
	resetAt time.Time
}

type ipRateLimiter struct {
	mu         sync.Mutex
	limit      int
	window     time.Duration
	clients    map[string]*ipRateWindow
	maxClients int
	now        func() time.Time
}

func newIPRateLimiter(limit int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limit:      limit,
		window:     window,
		clients:    make(map[string]*ipRateWindow),
		maxClients: 10000,
		now:        time.Now,
	}
}

func (l *ipRateLimiter) allow(ip string) (bool, int, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	for key, window := range l.clients {
		if !now.Before(window.resetAt) {
			delete(l.clients, key)
		}
	}

	window := l.clients[ip]
	if window == nil {
		if len(l.clients) >= l.maxClients {
			var oldestKey string
			var oldestReset time.Time
			for key, candidate := range l.clients {
				if oldestKey == "" || candidate.resetAt.Before(oldestReset) {
					oldestKey = key
					oldestReset = candidate.resetAt
				}
			}
			if oldestKey != "" {
				delete(l.clients, oldestKey)
			}
		}
		window = &ipRateWindow{resetAt: now.Add(l.window)}
		l.clients[ip] = window
	}

	window.count++
	remaining := l.limit - window.count
	if remaining < 0 {
		remaining = 0
	}
	return window.count <= l.limit, remaining, window.resetAt
}

func rateLimitClientIP(r *http.Request) string {
	remote := strings.TrimSpace(r.RemoteAddr)
	if remote == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(remote); err == nil {
		if host != "" {
			return host
		}
	}
	if ip := net.ParseIP(remote); ip != nil {
		return ip.String()
	}
	return remote
}

func parseTrustedProxyCIDRs(cidrs []string) []*net.IPNet {
	networks := make([]*net.IPNet, 0, len(cidrs))
	for _, cidr := range cidrs {
		if ip := net.ParseIP(cidr); ip != nil {
			bits := 128
			if ip.To4() != nil {
				ip = ip.To4()
				bits = 32
			}
			cidr = ip.String() + "/" + strconv.Itoa(bits)
		}
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			continue
		}
		ones, _ := network.Mask.Size()
		if ones == 0 {
			continue
		}
		networks = append(networks, network)
	}
	return networks
}

func trustedProxyMiddleware(trustedNetworks []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(trustedNetworks) == 0 {
				next.ServeHTTP(w, r)
				return
			}

			peer := rateLimitClientIP(r)
			peerIP := net.ParseIP(peer)
			trusted := peerIP != nil
			if trusted {
				trusted = false
				for _, network := range trustedNetworks {
					if network.Contains(peerIP) {
						trusted = true
						break
					}
				}
			}
			if !trusted {
				next.ServeHTTP(w, r)
				return
			}

			if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
				if ip := net.ParseIP(realIP); ip != nil {
					r.RemoteAddr = ip.String()
					next.ServeHTTP(w, r)
					return
				}
			}
			if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
				parts := strings.Split(forwarded, ",")
				for index := len(parts) - 1; index >= 0; index-- {
					if ip := net.ParseIP(strings.TrimSpace(parts[index])); ip != nil {
						r.RemoteAddr = ip.String()
						break
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.rateLimiter == nil {
			next.ServeHTTP(w, r)
			return
		}

		allowed, remaining, resetAt := s.rateLimiter.allow(rateLimitClientIP(r))
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(s.rateLimiter.limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetAt.Unix(), 10))

		if !allowed {
			now := s.rateLimiter.now()
			retryAfter := int(math.Ceil(resetAt.Sub(now).Seconds()))
			if retryAfter < 1 {
				retryAfter = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded; retry later")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) apiKeyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.apiKeyEnabled {
			next.ServeHTTP(w, r)
			return
		}
		candidate := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if candidate == "" {
			authorization := strings.TrimSpace(r.Header.Get("Authorization"))
			if strings.HasPrefix(strings.ToLower(authorization), "bearer ") {
				candidate = strings.TrimSpace(authorization[len("Bearer "):])
			}
		}

		valid := len(candidate) > 0 && constantTimeAPIKeyMatch(candidate, s.apiKey)
		if !valid {
			writeError(w, http.StatusUnauthorized, "invalid or missing API key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(self), payment=(), usb=(), clipboard-write=(self)")
		w.Header().Set("X-Permitted-Cross-Domain-Policies", "none")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		if strings.HasPrefix(r.URL.Path, "/api/v1") || strings.HasPrefix(r.URL.Path, "/website/api/v1") {
			w.Header().Set("Cache-Control", "no-store")
		}

		frameAncestors := "'none'"
		embedQuery := r.URL.Query().Get("embed")
		if r.URL.Path == "/embed" || embedQuery == "1" || strings.EqualFold(embedQuery, "true") {
			frameAncestors = "*"
		} else {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; connect-src 'self'; frame-src 'self' https://www.openstreetmap.org https://openstreetmap.org; object-src 'none'; base-uri 'none'; frame-ancestors "+frameAncestors)
		next.ServeHTTP(w, r)
	})
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(recorder, r)
			logger.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", recorder.status,
				"duration_ms", time.Since(started).Milliseconds(),
				"remote_addr", r.RemoteAddr,
			)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		return
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    http.StatusText(status),
			"message": message,
		},
	})
}
