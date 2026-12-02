package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"lifevault-service/internal/conf"

	"github.com/go-kratos/kratos/v2/log"
)

type loginWindow struct {
	count int
	until time.Time
}
type loginFailure struct {
	count              int
	retryAt, expiresAt time.Time
}
type loginGuard struct {
	mu                 sync.Mutex
	windows            map[string]loginWindow
	failures           map[string]loginFailure
	lastFailureCleanup time.Time
	now                func() time.Time
	pairLimit, ipLimit int
	busy               chan struct{}
	logger             *log.Helper
	trustedProxies     []*net.IPNet
}

func newLoginGuardFilter(c *conf.Auth, logger log.Logger) func(http.Handler) http.Handler {
	pairLimit, ipLimit, concurrent := 10, 60, 8
	if c != nil {
		if c.LoginMaxAttemptsPerMinute > 0 {
			pairLimit = int(c.LoginMaxAttemptsPerMinute)
		}
		if c.LoginMaxRequestsPerIp > 0 {
			ipLimit = int(c.LoginMaxRequestsPerIp)
		}
		if c.LoginMaxConcurrent > 0 {
			concurrent = int(c.LoginMaxConcurrent)
		}
	}
	g := &loginGuard{windows: make(map[string]loginWindow), failures: make(map[string]loginFailure), now: time.Now, pairLimit: pairLimit, ipLimit: ipLimit, busy: make(chan struct{}, concurrent), logger: log.NewHelper(logger)}
	if c != nil {
		for _, raw := range strings.Split(c.LoginTrustedProxyCidrs, ",") {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			_, network, err := net.ParseCIDR(strings.TrimSpace(raw))
			if err != nil {
				g.logger.Warnw("msg", "invalid trusted login proxy CIDR")
				continue
			}
			g.trustedProxies = append(g.trustedProxies, network)
		}
	}
	return g.filter
}

func (g *loginGuard) filter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/public/auth/login" {
			next.ServeHTTP(w, r)
			return
		}
		ip := g.clientIP(r)
		// The body-limit filter has already bounded this read. Reset it for Kratos.
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var request struct {
			Username string `json:"username"`
		}
		_ = json.Unmarshal(body, &request)
		username := strings.ToLower(strings.TrimSpace(request.Username))
		if username == "" {
			username = "?"
		}
		username = stringHash(username)
		if retry := g.allow(ip, username); retry > 0 {
			g.reject(w, retry)
			return
		}
		select {
		case g.busy <- struct{}{}:
			defer func() { <-g.busy }()
			observed := &loginStatusWriter{ResponseWriter: w}
			next.ServeHTTP(observed, r)
			g.noteResult(ip, username, observed.status)
		default:
			g.reject(w, time.Second)
		}
	})
}

type loginStatusWriter struct {
	http.ResponseWriter
	status int
}

func (w *loginStatusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *loginStatusWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}
func (w *loginStatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (g *loginGuard) clientIP(r *http.Request) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if !g.isTrustedProxy(peer) {
		return peer
	}
	forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(forwarded) - 1; i >= 0; i-- {
		candidate := net.ParseIP(strings.TrimSpace(forwarded[i]))
		if candidate == nil {
			return peer
		}
		if !g.isTrustedProxy(candidate.String()) {
			return candidate.String()
		}
	}
	return peer
}

func (g *loginGuard) isTrustedProxy(value string) bool {
	ip := net.ParseIP(value)
	if ip == nil {
		return false
	}
	for _, network := range g.trustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func (g *loginGuard) allow(ip, username string) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if len(g.windows) > 10000 {
		for key, value := range g.windows {
			if !now.Before(value.until) {
				delete(g.windows, key)
			}
		}
	}
	if now.Sub(g.lastFailureCleanup) >= time.Minute {
		for key, failure := range g.failures {
			if !now.Before(failure.expiresAt) {
				delete(g.failures, key)
			}
		}
		g.lastFailureCleanup = now
	}
	if len(g.windows) > 20000 {
		return time.Minute
	}
	keys := []struct {
		key   string
		limit int
	}{{"ip:" + ip, g.ipLimit}, {"pair:" + ip + ":" + username, g.pairLimit}}
	var retry time.Duration
	if failure := g.failures[keys[1].key]; now.Before(failure.retryAt) {
		retry = failure.retryAt.Sub(now)
	}
	for _, item := range keys {
		window := g.windows[item.key]
		if now.Before(window.until) && window.count >= item.limit && window.until.Sub(now) > retry {
			retry = window.until.Sub(now)
		}
	}
	if retry > 0 {
		return retry
	}
	for _, item := range keys {
		window := g.windows[item.key]
		if !now.Before(window.until) {
			window = loginWindow{until: now.Add(time.Minute)}
		}
		window.count++
		g.windows[item.key] = window
	}
	return 0
}

func (g *loginGuard) noteResult(ip, username string, status int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := "pair:" + ip + ":" + username
	if status >= 200 && status < 300 {
		delete(g.failures, key)
		return
	}
	now := g.now()
	failure := g.failures[key]
	if !now.Before(failure.expiresAt) {
		failure = loginFailure{}
	}
	failure.count++
	failure.expiresAt = now.Add(15 * time.Minute)
	if failure.count >= 3 {
		seconds := 1 << min(failure.count-3, 6)
		failure.retryAt = now.Add(time.Duration(seconds) * time.Second)
	}
	g.failures[key] = failure
}

func stringHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return string(sum[:])
}

func (g *loginGuard) reject(w http.ResponseWriter, retry time.Duration) {
	seconds := int((retry + time.Second - 1) / time.Second)
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	g.logger.Warnw("msg", "login request limited", "retry_after_seconds", seconds)
	http.Error(w, "too many login requests", http.StatusTooManyRequests)
}
