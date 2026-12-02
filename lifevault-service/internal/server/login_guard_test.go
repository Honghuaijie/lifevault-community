package server

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v2/log"
	"lifevault-service/internal/conf"
)

func TestLoginGuardLimitsPairAndReturnsRetryAfter(t *testing.T) {
	called := 0
	handler := requestBodyLimitFilter(newLoginGuardFilter(&conf.Auth{LoginMaxAttemptsPerMinute: 2, LoginMaxRequestsPerIp: 10}, log.DefaultLogger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called++ })))
	request := func(username string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/public/auth/login", strings.NewReader(`{"username":"`+username+`","password":"wrong"}`))
		r.RemoteAddr = "192.0.2.10:4000"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	request("alice")
	request("alice")
	blocked := request("alice")
	if blocked.Code != http.StatusTooManyRequests || blocked.Header().Get("Retry-After") == "" || called != 2 {
		t.Fatalf("blocked status=%d retry=%q called=%d", blocked.Code, blocked.Header().Get("Retry-After"), called)
	}
	if got := request("bob"); got.Code != http.StatusOK || called != 3 {
		t.Fatalf("other account status=%d called=%d", got.Code, called)
	}
}

func TestLoginGuardTrustsForwardedAddressOnlyFromConfiguredProxy(t *testing.T) {
	_, trusted, err := net.ParseCIDR("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	g := &loginGuard{trustedProxies: []*net.IPNet{trusted}}
	req := httptest.NewRequest(http.MethodPost, "/v1/public/auth/login", nil)
	req.Header.Set("X-Forwarded-For", "192.0.2.1, 198.51.100.8")
	req.RemoteAddr = "203.0.113.9:1234"
	if got := g.clientIP(req); got != "203.0.113.9" {
		t.Fatalf("untrusted peer accepted header: %q", got)
	}
	req.RemoteAddr = "10.0.0.2:1234"
	if got := g.clientIP(req); got != "198.51.100.8" {
		t.Fatalf("trusted peer client=%q", got)
	}
}

func TestLoginGuardBacksOffRepeatedFailures(t *testing.T) {
	called := 0
	handler := requestBodyLimitFilter(newLoginGuardFilter(&conf.Auth{LoginMaxAttemptsPerMinute: 10, LoginMaxRequestsPerIp: 60}, log.DefaultLogger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called++; w.WriteHeader(http.StatusUnauthorized) })))
	for i := 0; i < 4; i++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/public/auth/login", strings.NewReader(`{"username":"alice","password":"wrong"}`))
		req.RemoteAddr = "192.0.2.10:4000"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if i < 3 && response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status=%d", i, response.Code)
		}
		if i == 3 && (response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "") {
			t.Fatalf("backoff status=%d retry=%q", response.Code, response.Header().Get("Retry-After"))
		}
	}
	if called != 3 {
		t.Fatalf("bcrypt handler called %d times", called)
	}
}
