package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/service"

	"github.com/go-kratos/kratos/v2/middleware"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

type authCheckerFake struct {
	err               error
	checkedID         int32
	revokedSessionKey string
}

func (c *authCheckerFake) CheckActiveAccount(_ context.Context, accountID int32) error {
	c.checkedID = accountID
	return c.err
}

func (c *authCheckerFake) CheckActiveAccessToken(_ context.Context, accountID int32, sessionKey string, tokenVersion uint64) error {
	c.checkedID = accountID
	if c.revokedSessionKey != "" && sessionKey == c.revokedSessionKey {
		return httpErrors.E(httpErrors.ErrInvalidToken)
	}
	if tokenVersion == 0 {
		return httpErrors.E(httpErrors.ErrInvalidToken)
	}
	return c.err
}

func newAuthMiddlewareTestServer(t *testing.T, checker biz.ActiveAccountChecker) *httptest.Server {
	t.Helper()
	authConf := &conf.Auth{JwtSecret: "middleware-test-secret-at-least-32-bytes"}
	if checker == nil {
		checker = &authCheckerFake{}
	}
	srv := khttp.NewServer(
		khttp.ErrorEncoder(errorEncoder),
		khttp.Middleware(authMiddleware(authConf, checker)),
	)
	r := srv.Route("/")
	r.GET("/v1/public/ping", middlewareAwareHandler(t, func(context.Context) error {
		return nil
	}))
	r.GET("/health", middlewareAwareHandler(t, func(context.Context) error {
		return nil
	}))
	r.GET("/v1/user/account/get", middlewareAwareHandler(t, func(ctx context.Context) error {
		accountID, err := auth.RequireAccountID(ctx)
		if err != nil {
			return err
		}
		if accountID != 42 {
			t.Fatalf("account_id: got %d want 42", accountID)
		}
		return nil
	}))
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return ts
}

func middlewareAwareHandler(t *testing.T, verify func(context.Context) error) khttp.HandlerFunc {
	t.Helper()
	return func(ctx khttp.Context) error {
		h := ctx.Middleware(func(nextCtx context.Context, _ interface{}) (interface{}, error) {
			if err := verify(nextCtx); err != nil {
				return nil, err
			}
			return map[string]string{"status": "ok"}, nil
		})
		out, err := h(ctx, nil)
		if err != nil {
			return err
		}
		return ctx.JSON(stdhttp.StatusOK, out)
	}
}

func TestAuthMiddlewarePublicRoutesReachNextWithoutCookie(t *testing.T) {
	ts := newAuthMiddlewareTestServer(t, nil)

	resp, err := stdhttp.Get(ts.URL + "/v1/public/ping")
	if err != nil {
		t.Fatalf("get public route: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("status: got %d want %d body=%s", resp.StatusCode, stdhttp.StatusOK, body)
	}
	if !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("expected public route to reach next handler, body=%s", body)
	}
}

func TestAuthMiddlewarePrivateRouteWithoutCookieReturnsMissingToken(t *testing.T) {
	ts := newAuthMiddlewareTestServer(t, nil)

	resp, err := stdhttp.Get(ts.URL + "/v1/user/account/get")
	if err != nil {
		t.Fatalf("get private route: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	if resp.StatusCode != stdhttp.StatusUnauthorized {
		t.Fatalf("status: got %d want %d body=%s", resp.StatusCode, stdhttp.StatusUnauthorized, body)
	}
	if !strings.Contains(string(body), `"code":40101`) {
		t.Fatalf("expected ErrMissingToken response, body=%s", body)
	}
}

func TestAuthMiddlewareValidAccessCookieInjectsAccountID(t *testing.T) {
	token, err := auth.GenerateJWT("middleware-test-secret-at-least-32-bytes", auth.JWTClaims{
		AccountID:    42,
		SessionKey:   "session-42",
		TokenVersion: 1,
		ExpiresAt:    time.Now().Add(time.Minute).Unix(),
	}, time.Minute)
	if err != nil {
		t.Fatalf("generate jwt: %v", err)
	}
	checker := &authCheckerFake{}
	ts := newAuthMiddlewareTestServer(t, checker)

	req, err := stdhttp.NewRequest(stdhttp.MethodGet, ts.URL+"/v1/user/account/get", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(&stdhttp.Cookie{Name: service.AccessCookieName, Value: token})
	resp, err := stdhttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get private route: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("status: got %d want %d body=%s", resp.StatusCode, stdhttp.StatusOK, body)
	}
	if !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("expected next handler response, body=%s", body)
	}
	if checker.checkedID != 42 {
		t.Fatalf("active checker account_id: got %d want 42", checker.checkedID)
	}
}

func TestAuthMiddlewareRejectsRevokedAccessSession(t *testing.T) {
	secret := "middleware-test-secret-at-least-32-bytes"
	token := signedAccessTokenForTest(t, secret, map[string]any{
		"account_id":    42,
		"exp":           time.Now().Add(time.Minute).Unix(),
		"sid":           "session-42",
		"token_version": 7,
	})
	checker := &authCheckerFake{revokedSessionKey: "session-42"}
	ts := newAuthMiddlewareTestServer(t, checker)

	req, err := stdhttp.NewRequest(stdhttp.MethodGet, ts.URL+"/v1/user/account/get", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(&stdhttp.Cookie{Name: service.AccessCookieName, Value: token})
	resp, err := stdhttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get private route: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != stdhttp.StatusUnauthorized {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status: got %d want %d body=%s", resp.StatusCode, stdhttp.StatusUnauthorized, body)
	}
}

func signedAccessTokenForTest(t *testing.T, secret string, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		t.Fatalf("marshal JWT header: %v", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal JWT claims: %v", err)
	}
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(input))
	return input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestAuthMiddlewareDisabledAccountReturnsAccountDisabled(t *testing.T) {
	token, err := auth.GenerateJWT("middleware-test-secret-at-least-32-bytes", auth.JWTClaims{
		AccountID:    42,
		SessionKey:   "session-42",
		TokenVersion: 1,
		ExpiresAt:    time.Now().Add(time.Minute).Unix(),
	}, time.Minute)
	if err != nil {
		t.Fatalf("generate jwt: %v", err)
	}
	checker := &authCheckerFake{err: httpErrors.E(biz.ErrAccountDisabled)}
	ts := newAuthMiddlewareTestServer(t, checker)

	req, err := stdhttp.NewRequest(stdhttp.MethodGet, ts.URL+"/v1/user/account/get", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(&stdhttp.Cookie{Name: service.AccessCookieName, Value: token})
	resp, err := stdhttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get private route: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	if resp.StatusCode != stdhttp.StatusForbidden {
		t.Fatalf("status: got %d want %d body=%s", resp.StatusCode, stdhttp.StatusForbidden, body)
	}
	if !strings.Contains(string(body), `"code":40301`) {
		t.Fatalf("expected ErrAccountDisabled response, body=%s", body)
	}
	if checker.checkedID != 42 {
		t.Fatalf("active checker account_id: got %d want 42", checker.checkedID)
	}
}

func TestAuthMiddlewareExpiredJWTReturnsExpiredToken(t *testing.T) {
	token, err := auth.GenerateJWT("middleware-test-secret-at-least-32-bytes", auth.JWTClaims{
		AccountID: 42,
		ExpiresAt: time.Now().Add(-time.Minute).Unix(),
	}, time.Minute)
	if err != nil {
		t.Fatalf("generate jwt: %v", err)
	}
	ts := newAuthMiddlewareTestServer(t, nil)

	req, err := stdhttp.NewRequest(stdhttp.MethodGet, ts.URL+"/v1/user/account/get", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(&stdhttp.Cookie{Name: service.AccessCookieName, Value: token})
	resp, err := stdhttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get private route: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	if resp.StatusCode != stdhttp.StatusUnauthorized {
		t.Fatalf("status: got %d want %d body=%s", resp.StatusCode, stdhttp.StatusUnauthorized, body)
	}
	if !strings.Contains(string(body), `"code":40103`) {
		t.Fatalf("expected ErrExpiredToken response, body=%s", body)
	}
}

func TestCORSCredentialsUseConfiguredOriginsWithoutWildcard(t *testing.T) {
	srv := khttp.NewServer(
		khttp.Filter(corsFilter(&conf.Server_HTTP{
			AllowedOrigins: []string{"http://localhost:5173"},
		})),
	)
	srv.Route("/").OPTIONS("/v1/public/auth/login", func(ctx khttp.Context) error {
		return ctx.String(stdhttp.StatusNoContent, "")
	})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	req, err := stdhttp.NewRequest(stdhttp.MethodOptions, ts.URL+"/v1/public/auth/login", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := stdhttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("options request: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allow origin: got %q want configured origin", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("allow credentials: got %q want true", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got == "*" {
		t.Fatalf("credentialed CORS must not use wildcard origin")
	}
}

func TestCORSEmptyOriginsLeavesSameOriginWithoutWildcard(t *testing.T) {
	srv := khttp.NewServer(
		khttp.Filter(corsFilter(&conf.Server_HTTP{})),
	)
	srv.Route("/").OPTIONS("/v1/public/auth/login", func(ctx khttp.Context) error {
		return ctx.String(stdhttp.StatusNoContent, "")
	})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	req, err := stdhttp.NewRequest(stdhttp.MethodOptions, ts.URL+"/v1/public/auth/login", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Origin", "https://app.example.test")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := stdhttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("options request: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("allow origin: got %q want empty for same-origin-only config", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("allow credentials: got %q want empty for same-origin-only config", got)
	}
}

var _ middleware.Middleware = authMiddleware(&conf.Auth{}, &authCheckerFake{})
