package server

import (
	"context"
	"strings"

	authpkg "lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/service"

	"github.com/go-kratos/kratos/v2/middleware"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

func authMiddleware(c *conf.Auth, checker biz.ActiveAccountChecker) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req interface{}) (interface{}, error) {
			httpReq, ok := khttp.RequestFromServerContext(ctx)
			if !ok || httpReq == nil || !isPrivateUserPath(httpReq.URL.Path) {
				return next(ctx, req)
			}

			cookie, err := httpReq.Cookie(service.AccessCookieName)
			if err != nil || strings.TrimSpace(cookie.Value) == "" {
				return nil, httpErrors.E(httpErrors.ErrMissingToken)
			}
			if c == nil || strings.TrimSpace(c.JwtSecret) == "" {
				return nil, httpErrors.EWithMessage(httpErrors.ErrConfigInvalid, "AUTH_JWT_SECRET 未配置")
			}
			claims, err := authpkg.ParseJWT(c.JwtSecret, cookie.Value)
			if err != nil {
				if err == authpkg.ErrExpiredToken {
					return nil, httpErrors.E(httpErrors.ErrExpiredToken)
				}
				return nil, httpErrors.E(httpErrors.ErrInvalidToken)
			}
			if checker == nil {
				return nil, httpErrors.EWithMessage(httpErrors.ErrConfigInvalid, "active account checker 未配置")
			}
			if err := checker.CheckActiveAccessToken(ctx, claims.AccountID, claims.SessionKey, claims.TokenVersion); err != nil {
				return nil, err
			}
			return next(authpkg.WithAccountID(ctx, claims.AccountID), req)
		}
	}
}

func isPrivateUserPath(path string) bool {
	return path == "/v1/user" || strings.HasPrefix(path, "/v1/user/")
}
