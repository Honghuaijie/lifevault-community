package service

import (
	"bytes"
	"context"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

type serviceAuthAccountRepo struct {
	accounts map[int32]*biz.Account
}

func newServiceAuthAccountRepo(t *testing.T) *serviceAuthAccountRepo {
	return newServiceAuthAccountRepoWithPassword(t, "correct-password")
}

func newServiceAuthAccountRepoWithPassword(t *testing.T, password string) *serviceAuthAccountRepo {
	t.Helper()
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	now := time.Now().UTC()
	return &serviceAuthAccountRepo{
		accounts: map[int32]*biz.Account{
			7: {
				ID:                7,
				Username:          "alice",
				PasswordHash:      passwordHash,
				Status:            1,
				TokenVersion:      1,
				PasswordChangedAt: now.Add(-time.Hour),
				CreatedAt:         now.Add(-time.Hour),
				UpdatedAt:         now.Add(-time.Hour),
			},
		},
	}
}

func (r *serviceAuthAccountRepo) GetByUsername(_ context.Context, username string) (*biz.Account, error) {
	for _, account := range r.accounts {
		if account.Username == biz.NormalizeUsername(username) {
			copied := *account
			return &copied, nil
		}
	}
	return nil, nil
}

func (r *serviceAuthAccountRepo) GetByID(_ context.Context, id int32) (*biz.Account, error) {
	account := r.accounts[id]
	if account == nil {
		return nil, nil
	}
	copied := *account
	return &copied, nil
}

func (serviceAuthAccountRepo) Create(context.Context, *biz.Account) (*biz.Account, error) {
	return nil, nil
}

func (r *serviceAuthAccountRepo) UpdatePassword(_ context.Context, id int32, passwordHash string, changedAt time.Time) error {
	account := r.accounts[id]
	account.PasswordHash = passwordHash
	account.PasswordChangedAt = changedAt
	return nil
}

func (r *serviceAuthAccountRepo) IncrementTokenVersion(_ context.Context, id int32) error {
	r.accounts[id].TokenVersion++
	return nil
}

type serviceAuthSessionRepo struct {
	sessions []*biz.Session
	nextID   int32
}

func (r *serviceAuthSessionRepo) Create(_ context.Context, session *biz.Session) (*biz.Session, error) {
	r.nextID++
	copied := *session
	copied.ID = r.nextID
	r.sessions = append(r.sessions, &copied)
	return &copied, nil
}

func (r *serviceAuthSessionRepo) GetActiveByTokenHash(_ context.Context, tokenHash string, now time.Time) (*biz.Session, error) {
	for _, session := range r.sessions {
		if session.TokenHash == tokenHash && session.RevokedAt == nil && session.ExpiresAt.After(now) {
			copied := *session
			return &copied, nil
		}
	}
	return nil, nil
}

func (r *serviceAuthSessionRepo) GetActiveBySessionKey(_ context.Context, accountID int32, sessionKey string, tokenVersion uint64, now time.Time) (*biz.Session, error) {
	for _, session := range r.sessions {
		if session.AccountID == accountID && session.SessionKey == sessionKey && session.TokenVersion == tokenVersion && session.RevokedAt == nil && session.ExpiresAt.After(now) {
			copied := *session
			return &copied, nil
		}
	}
	return nil, nil
}

func (r *serviceAuthSessionRepo) Rotate(_ context.Context, accountID int32, oldTokenHash string, newTokenHash string, expiresAt time.Time) error {
	now := time.Now().UTC()
	for _, session := range r.sessions {
		if session.AccountID == accountID && session.TokenHash == oldTokenHash && session.RevokedAt == nil {
			session.RevokedAt = &now
			_, err := r.Create(context.Background(), &biz.Session{
				AccountID:    accountID,
				SessionKey:   session.SessionKey,
				TokenVersion: session.TokenVersion,
				TokenHash:    newTokenHash,
				ExpiresAt:    expiresAt,
			})
			return err
		}
	}
	return nil
}

func (r *serviceAuthSessionRepo) Revoke(_ context.Context, accountID int32, tokenHash string, revokedAt time.Time) error {
	for _, session := range r.sessions {
		if session.AccountID == accountID && session.TokenHash == tokenHash && session.RevokedAt == nil {
			session.RevokedAt = &revokedAt
			return nil
		}
	}
	return nil
}

func (r *serviceAuthSessionRepo) RevokeAll(_ context.Context, accountID int32, revokedAt time.Time) error {
	for _, session := range r.sessions {
		if session.AccountID == accountID && session.RevokedAt == nil {
			revokedAtCopy := revokedAt
			session.RevokedAt = &revokedAtCopy
		}
	}
	return nil
}

func (serviceAuthSessionRepo) Touch(context.Context, int32, time.Time) error {
	return nil
}

type serviceAuthTx struct{}

func (serviceAuthTx) ExecTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func newServiceAuthHTTPServer(t *testing.T) *httptest.Server {
	t.Helper()
	logger := log.NewStdLogger(io.Discard)
	authConf := &conf.Auth{
		JwtSecret:    "service-test-secret-at-least-32-bytes",
		CookieSecure: true,
		CookieDomain: "example.test",
	}
	authUC := biz.NewAuthUsecase(
		newServiceAuthAccountRepo(t),
		&serviceAuthSessionRepo{},
		serviceAuthTx{},
		biz.AuthOptions{
			JWTSecret:  authConf.JwtSecret,
			AccessTTL:  time.Minute,
			RefreshTTL: time.Hour,
		},
		logger,
	)
	srv := khttp.NewServer(
		khttp.ErrorEncoder(errorEncoderForServiceAuthTest),
		khttp.Middleware(func(next middleware.Handler) middleware.Handler {
			return func(ctx context.Context, req interface{}) (interface{}, error) {
				return next(auth.WithAccountID(ctx, 7), req)
			}
		}),
	)
	v1.RegisterAuthHTTPServer(srv, NewAuthService(authUC, authConf))
	return httptest.NewServer(srv)
}

func errorEncoderForServiceAuthTest(w stdhttp.ResponseWriter, r *stdhttp.Request, err error) {
	w.WriteHeader(stdhttp.StatusInternalServerError)
	_, _ = w.Write([]byte(err.Error()))
}

func TestAuthServiceLoginSetsHttpOnlyCookiesWithoutJSONTokens(t *testing.T) {
	ts := newServiceAuthHTTPServer(t)
	defer ts.Close()

	resp, err := stdhttp.Post(ts.URL+"/v1/public/auth/login", "application/json", bytes.NewReader([]byte(`{"username":"alice","password":"correct-password"}`)))
	if err != nil {
		t.Fatalf("post login: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read login body: %v", err)
	}

	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("status: got %d want %d body=%s", resp.StatusCode, stdhttp.StatusOK, body)
	}
	cookies := resp.Cookies()
	accessCookie := findCookie(cookies, AccessCookieName)
	refreshCookie := findCookie(cookies, RefreshCookieName)
	if accessCookie == nil || refreshCookie == nil {
		t.Fatalf("expected access and refresh cookies, got %#v", cookies)
	}
	assertAuthCookie(t, accessCookie)
	assertAuthCookie(t, refreshCookie)
	bodyText := string(body)
	if strings.Contains(bodyText, accessCookie.Value) || strings.Contains(bodyText, refreshCookie.Value) {
		t.Fatalf("response body leaked a token: %s", bodyText)
	}
	if strings.Contains(bodyText, "access_token") || strings.Contains(bodyText, "refresh_token") {
		t.Fatalf("response body contains token fields: %s", bodyText)
	}
}

func TestAuthServiceLogoutExpiresBothCookies(t *testing.T) {
	ts := newServiceAuthHTTPServer(t)
	defer ts.Close()

	loginResp, err := stdhttp.Post(ts.URL+"/v1/public/auth/login", "application/json", bytes.NewReader([]byte(`{"username":"alice","password":"correct-password"}`)))
	if err != nil {
		t.Fatalf("post login: %v", err)
	}
	defer loginResp.Body.Close()

	req, err := stdhttp.NewRequest(stdhttp.MethodPost, ts.URL+"/v1/user/auth/logout", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatalf("new logout request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for _, cookie := range loginResp.Cookies() {
		req.AddCookie(cookie)
	}
	logoutResp, err := stdhttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post logout: %v", err)
	}
	defer logoutResp.Body.Close()

	if logoutResp.StatusCode != stdhttp.StatusOK {
		body, _ := io.ReadAll(logoutResp.Body)
		t.Fatalf("status: got %d want %d body=%s", logoutResp.StatusCode, stdhttp.StatusOK, body)
	}
	accessCookie := findCookie(logoutResp.Cookies(), AccessCookieName)
	refreshCookie := findCookie(logoutResp.Cookies(), RefreshCookieName)
	if accessCookie == nil || refreshCookie == nil {
		t.Fatalf("expected expired access and refresh cookies, got %#v", logoutResp.Cookies())
	}
	assertExpiredCookie(t, accessCookie)
	assertExpiredCookie(t, refreshCookie)
}

func TestAuthServiceChangePasswordPreservesPasswordWhitespace(t *testing.T) {
	logger := log.NewStdLogger(io.Discard)
	accounts := newServiceAuthAccountRepoWithPassword(t, " old-password ")
	authUC := biz.NewAuthUsecase(
		accounts,
		&serviceAuthSessionRepo{},
		serviceAuthTx{},
		biz.AuthOptions{
			JWTSecret:  "service-test-secret-at-least-32-bytes",
			AccessTTL:  time.Minute,
			RefreshTTL: time.Hour,
		},
		logger,
	)
	svc := NewAuthService(authUC, &conf.Auth{})

	_, err := svc.ChangePassword(auth.WithAccountID(context.Background(), 7), &v1.ChangePasswordRequest{
		CurrentPassword: " old-password ",
		NewPassword:     " new-password ",
	})
	if err != nil {
		t.Fatalf("change password with surrounding spaces: %v", err)
	}
	storedHash := accounts.accounts[7].PasswordHash
	if err := auth.VerifyPassword(storedHash, " new-password "); err != nil {
		t.Fatalf("new password whitespace was not preserved: %v", err)
	}
	if err := auth.VerifyPassword(storedHash, "new-password"); err == nil {
		t.Fatalf("trimmed new password unexpectedly verifies")
	}
}

func findCookie(cookies []*stdhttp.Cookie, name string) *stdhttp.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func assertAuthCookie(t *testing.T, cookie *stdhttp.Cookie) {
	t.Helper()
	if cookie.Value == "" {
		t.Fatalf("%s cookie is empty", cookie.Name)
	}
	if cookie.Path != "/" {
		t.Fatalf("%s path: got %q want /", cookie.Name, cookie.Path)
	}
	if !cookie.HttpOnly {
		t.Fatalf("%s missing HttpOnly", cookie.Name)
	}
	if cookie.SameSite != stdhttp.SameSiteLaxMode {
		t.Fatalf("%s SameSite: got %v want Lax", cookie.Name, cookie.SameSite)
	}
	if !cookie.Secure {
		t.Fatalf("%s missing Secure", cookie.Name)
	}
	if cookie.Domain != "example.test" {
		t.Fatalf("%s domain: got %q want example.test", cookie.Name, cookie.Domain)
	}
}

func assertExpiredCookie(t *testing.T, cookie *stdhttp.Cookie) {
	t.Helper()
	if cookie.Value != "" {
		t.Fatalf("%s value: got %q want empty", cookie.Name, cookie.Value)
	}
	if cookie.MaxAge >= 0 {
		t.Fatalf("%s max age: got %d want negative", cookie.Name, cookie.MaxAge)
	}
	if cookie.Expires.After(time.Now()) {
		t.Fatalf("%s expires in the future: %s", cookie.Name, cookie.Expires)
	}
	if !cookie.HttpOnly {
		t.Fatalf("%s missing HttpOnly", cookie.Name)
	}
	if cookie.SameSite != stdhttp.SameSiteLaxMode {
		t.Fatalf("%s SameSite: got %v want Lax", cookie.Name, cookie.SameSite)
	}
}
