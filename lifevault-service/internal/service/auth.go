package service

import (
	"context"
	"strings"

	v1 "lifevault-service/api/all-pb-go/v1"
	authctx "lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"

	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

type AuthService struct {
	v1.UnimplementedAuthServer

	uc      *biz.AuthUsecase
	cookies authCookieConfig
}

func NewAuthService(uc *biz.AuthUsecase, c *conf.Auth) *AuthService {
	return &AuthService{
		uc:      uc,
		cookies: newAuthCookieConfig(c),
	}
}

func (s *AuthService) Login(ctx context.Context, req *v1.LoginRequest) (*v1.LoginReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	data, pair, err := s.uc.Login(ctx, &biz.LoginInput{
		Username:  req.GetUsername(),
		Password:  req.GetPassword(),
		UserAgent: requestUserAgent(ctx),
	})
	if err != nil {
		return nil, err
	}
	setAuthCookies(ctx, s.cookies, pair)
	return &v1.LoginReply{Code: 0, Message: successMessage("Login"), Data: data}, nil
}

func (s *AuthService) Refresh(ctx context.Context, _ *v1.RefreshRequest) (*v1.RefreshReply, error) {
	refreshToken, ok := readCookieFromRequest(ctx, RefreshCookieName)
	if !ok {
		return nil, httpErrors.E(httpErrors.ErrMissingToken)
	}
	data, pair, err := s.uc.Refresh(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	setAuthCookies(ctx, s.cookies, pair)
	return &v1.RefreshReply{Code: 0, Message: successMessage("Refresh"), Data: data}, nil
}

func (s *AuthService) Logout(ctx context.Context, _ *v1.LogoutRequest) (*v1.LogoutReply, error) {
	accountID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	refreshToken, _ := readCookieFromRequest(ctx, RefreshCookieName)
	if err := s.uc.Logout(ctx, accountID, refreshToken); err != nil {
		return nil, err
	}
	expireAuthCookies(ctx, s.cookies)
	return &v1.LogoutReply{Code: 0, Message: successMessage("Logout"), Data: &v1.LogoutReply_Data{}}, nil
}

func (s *AuthService) LogoutAll(ctx context.Context, _ *v1.LogoutAllRequest) (*v1.LogoutAllReply, error) {
	accountID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.LogoutAll(ctx, accountID); err != nil {
		return nil, err
	}
	expireAuthCookies(ctx, s.cookies)
	return &v1.LogoutAllReply{Code: 0, Message: successMessage("LogoutAll"), Data: &v1.LogoutAllReply_Data{}}, nil
}

func (s *AuthService) GetAccount(ctx context.Context, _ *v1.GetAccountRequest) (*v1.GetAccountReply, error) {
	accountID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	data, err := s.uc.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	return &v1.GetAccountReply{Code: 0, Message: successMessage("GetAccount"), Data: data}, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, req *v1.ChangePasswordRequest) (*v1.ChangePasswordReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	accountID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	currentPassword := req.GetCurrentPassword()
	newPassword := req.GetNewPassword()
	if strings.TrimSpace(currentPassword) == "" || strings.TrimSpace(newPassword) == "" {
		return nil, httpErrors.EWithMessage(httpErrors.ErrMissingRequiredField, "current_password 和 new_password 不能为空")
	}
	if err := s.uc.ChangePassword(ctx, accountID, currentPassword, newPassword); err != nil {
		return nil, err
	}
	expireAuthCookies(ctx, s.cookies)
	return &v1.ChangePasswordReply{Code: 0, Message: successMessage("ChangePassword"), Data: &v1.ChangePasswordReply_Data{}}, nil
}

func requestUserAgent(ctx context.Context) string {
	req, ok := khttp.RequestFromServerContext(ctx)
	if !ok || req == nil {
		return ""
	}
	return req.UserAgent()
}
