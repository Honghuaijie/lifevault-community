package service

import (
	"context"
	"net/http"
	"time"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"

	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

const (
	AccessCookieName  = "lv_access"
	RefreshCookieName = "lv_refresh"
)

type authCookieConfig struct {
	secure bool
	domain string
}

func newAuthCookieConfig(c *conf.Auth) authCookieConfig {
	if c == nil {
		return authCookieConfig{}
	}
	return authCookieConfig{
		secure: c.CookieSecure,
		domain: c.CookieDomain,
	}
}

func setAuthCookies(ctx context.Context, cfg authCookieConfig, pair *biz.TokenPair) {
	if pair == nil {
		return
	}
	khttp.SetCookie(ctx, authCookie(cfg, AccessCookieName, pair.AccessToken, pair.AccessExpiresAt))
	khttp.SetCookie(ctx, authCookie(cfg, RefreshCookieName, pair.RefreshToken, pair.RefreshExpiresAt))
}

func expireAuthCookies(ctx context.Context, cfg authCookieConfig) {
	expiresAt := time.Unix(0, 0).UTC()
	khttp.SetCookie(ctx, expiredAuthCookie(cfg, AccessCookieName, expiresAt))
	khttp.SetCookie(ctx, expiredAuthCookie(cfg, RefreshCookieName, expiresAt))
}

func authCookie(cfg authCookieConfig, name string, value string, expiresAt time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Domain:   cfg.domain,
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   cfg.secure,
		SameSite: http.SameSiteLaxMode,
	}
}

func expiredAuthCookie(cfg authCookieConfig, name string, expiresAt time.Time) *http.Cookie {
	cookie := authCookie(cfg, name, "", expiresAt)
	cookie.MaxAge = -1
	return cookie
}

func readCookieFromRequest(ctx context.Context, name string) (string, bool) {
	req, ok := khttp.RequestFromServerContext(ctx)
	if !ok || req == nil {
		return "", false
	}
	cookie, err := req.Cookie(name)
	if err != nil || cookie == nil {
		return "", false
	}
	return cookie.Value, true
}
