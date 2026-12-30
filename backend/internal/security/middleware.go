package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"axiom.ngoprek.digital/backend/internal/platform"
)

const (
	SessionCookieName = "axiom_session"
	CSRFCookieName    = "axiom_csrf"
	CSRFHeaderName    = "X-AXIOM-CSRF"
)

type Guard struct {
	mu           sync.RWMutex
	sessions     map[string]string // sessionToken -> csrfToken
	accessPIN    string
	limiter      *rateLimiter
	maxBodyBytes int64
}

func NewGuard(accessPIN string) *Guard {
	return &Guard{
		sessions:     make(map[string]string),
		accessPIN:    accessPIN,
		limiter:      newRateLimiter(120, time.Minute),
		maxBodyBytes: 8 << 20, // 8 MiB request body cap
	}
}

func (g *Guard) IssueSession(w http.ResponseWriter) (string, string) {
	sess := randomHex(32)
	csrf := randomHex(24)
	g.mu.Lock()
	g.sessions[sess] = csrf
	g.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    sess,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    csrf,
		Path:     "/",
		HttpOnly: false, // readable by same-origin WASM frontend for X-AXIOM-CSRF header
		SameSite: http.SameSiteStrictMode,
	})
	return sess, csrf
}

func (g *Guard) VerifyPIN(pin string) bool {
	if g.accessPIN == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(pin), []byte(g.accessPIN)) == 1
}

func (g *Guard) RequiresPIN() bool {
	return g.accessPIN != ""
}

func (g *Guard) ValidateSession(r *http.Request) (string, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	g.mu.RLock()
	csrf, ok := g.sessions[c.Value]
	g.mu.RUnlock()
	return csrf, ok
}

// SecurityHeaders attaches OWASP-aligned browser security headers and WASM-safe CSP.
func SecurityHeaders(scriptHashes ...string) func(http.Handler) http.Handler {
	scriptSrc := "script-src 'self' 'wasm-unsafe-eval'"
	if len(scriptHashes) > 0 {
		scriptSrc += " " + strings.Join(scriptHashes, " ")
	}
	csp := strings.Join([]string{
		"default-src 'self'",
		scriptSrc,
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:",
		"font-src 'self' data:",
		"connect-src 'self' ws://127.0.0.1:* ws://localhost:* http://127.0.0.1:* http://localhost:*",
		"object-src 'none'",
		"base-uri 'self'",
		"frame-ancestors 'none'",
	}, "; ")

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", csp)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			next.ServeHTTP(w, r)
		})
	}
}

// BodyLimit enforces request size limits.
func (g *Guard) BodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, g.maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// RateLimit protects local APIs against accidental runaway loops.
func (g *Guard) RateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		if !g.limiter.allow(host) {
			w.Header().Set("Retry-After", "5")
			platform.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests; slow down and retry shortly.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ProtectAPI validates local session + double-submit CSRF token on mutating methods.
func (g *Guard) ProtectAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Auth bootstrap & health endpoints are accessible to establish session
		if r.URL.Path == "/api/v1/health" || r.URL.Path == "/api/v1/auth/session" || r.URL.Path == "/api/v1/auth/unlock" {
			next.ServeHTTP(w, r)
			return
		}

		expectedCSRF, ok := g.ValidateSession(r)
		if !ok {
			if g.RequiresPIN() {
				platform.WriteError(w, http.StatusUnauthorized, "session_required", "Local workspace is locked. Unlock with your access PIN first.")
				return
			}
			// Allow safe read-only GET requests on loopback without issuing a competing Set-Cookie
			// (/api/v1/auth/session is the sole canonical session/CSRF issuer).
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			platform.WriteError(w, http.StatusUnauthorized, "session_required", "Missing AXIOM local session. Refresh workspace to obtain a session.")
			return
		}

		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			provided := r.Header.Get(CSRFHeaderName)
			if subtle.ConstantTimeCompare([]byte(provided), []byte(expectedCSRF)) != 1 {
				platform.WriteError(w, http.StatusForbidden, "csrf_invalid", "Missing or invalid X-AXIOM-CSRF header.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func randomHex(bytesLen int) string {
	b := make([]byte, bytesLen)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type bucket struct {
	tokens     float64
	lastRefill time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	max     float64
	rate    float64 // tokens per second
}

func newRateLimiter(perMinute int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		buckets: make(map[string]*bucket),
		max:     float64(perMinute),
		rate:    float64(perMinute) / window.Seconds(),
	}
}

func (rl *rateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.buckets[key]
	if !ok {
		b = &bucket{tokens: rl.max, lastRefill: now}
		rl.buckets[key] = b
	}
	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens = min(rl.max, b.tokens+elapsed*rl.rate)
	b.lastRefill = now
	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
	return true
}
