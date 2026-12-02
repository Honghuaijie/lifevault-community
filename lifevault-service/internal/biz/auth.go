package biz

import (
	"context"
	"errors"
	"strings"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	authpkg "lifevault-service/internal/auth"
	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
)

var (
	ErrInvalidCredentials      = httpErrors.ErrInvalidCredentials
	ErrAccountDisabled         = httpErrors.ErrAccountDisabled
	ErrSessionExpired          = httpErrors.ErrSessionExpired
	ErrInvalidRefreshSession   = httpErrors.ErrInvalidRefreshSession
	ErrCurrentPasswordMismatch = httpErrors.ErrCurrentPasswordMismatch
)

type AuthOptions struct {
	JWTSecret  string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type LoginInput struct {
	Username  string
	Password  string
	UserAgent string
}

type TokenPair struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

type AuthUsecase struct {
	accounts AccountRepo
	sessions SessionRepo
	tx       Transaction
	options  AuthOptions
	log      *log.Helper
}

type ActiveAccountChecker interface {
	CheckActiveAccount(context.Context, int32) error
	CheckActiveAccessToken(context.Context, int32, string, uint64) error
}

func NewAuthUsecase(accounts AccountRepo, sessions SessionRepo, tx Transaction, options AuthOptions, logger log.Logger) *AuthUsecase {
	return &AuthUsecase{
		accounts: accounts,
		sessions: sessions,
		tx:       tx,
		options:  options.withDefaults(),
		log:      log.NewHelper(logger),
	}
}

func (uc *AuthUsecase) CheckActiveAccount(ctx context.Context, accountID int32) error {
	account, err := uc.accounts.GetByID(ctx, accountID)
	if err != nil {
		return err
	}
	if account == nil {
		return httpErrors.E(httpErrors.ErrInvalidToken)
	}
	if account.Status != 1 {
		return httpErrors.E(ErrAccountDisabled)
	}
	return nil
}

func (uc *AuthUsecase) CheckActiveAccessToken(ctx context.Context, accountID int32, sessionKey string, tokenVersion uint64) error {
	if strings.TrimSpace(sessionKey) == "" || tokenVersion == 0 {
		return httpErrors.E(httpErrors.ErrInvalidToken)
	}
	account, err := uc.accounts.GetByID(ctx, accountID)
	if err != nil {
		return err
	}
	if account == nil || account.TokenVersion != tokenVersion {
		return httpErrors.E(httpErrors.ErrInvalidToken)
	}
	if account.Status != 1 {
		return httpErrors.E(ErrAccountDisabled)
	}
	session, err := uc.sessions.GetActiveBySessionKey(ctx, accountID, sessionKey, tokenVersion, time.Now().UTC())
	if err != nil {
		return err
	}
	if session == nil {
		return httpErrors.E(httpErrors.ErrInvalidToken)
	}
	return nil
}

func NewAuthOptions(c *conf.Auth) AuthOptions {
	if c == nil {
		return AuthOptions{}
	}
	options := AuthOptions{
		JWTSecret: c.JwtSecret,
	}
	if c.AccessTtl != nil {
		options.AccessTTL = c.AccessTtl.AsDuration()
	}
	if c.RefreshTtl != nil {
		options.RefreshTTL = c.RefreshTtl.AsDuration()
	}
	return options
}

func (o AuthOptions) withDefaults() AuthOptions {
	if o.AccessTTL <= 0 {
		o.AccessTTL = 15 * time.Minute
	}
	if o.RefreshTTL <= 0 {
		o.RefreshTTL = 30 * 24 * time.Hour
	}
	return o
}

func (uc *AuthUsecase) Login(ctx context.Context, input *LoginInput) (*v1.LoginReply_Data, *TokenPair, error) {
	if input == nil {
		return nil, nil, httpErrors.E(ErrInvalidCredentials)
	}
	account, err := uc.accounts.GetByUsername(ctx, NormalizeUsername(input.Username))
	if err != nil {
		return nil, nil, err
	}
	if account == nil {
		return nil, nil, httpErrors.E(ErrInvalidCredentials)
	}
	if err := authpkg.VerifyPassword(account.PasswordHash, input.Password); err != nil {
		if errors.Is(err, authpkg.ErrPasswordMismatch) {
			return nil, nil, httpErrors.E(ErrInvalidCredentials)
		}
		return nil, nil, err
	}
	if account.Status != 1 {
		return nil, nil, httpErrors.E(ErrAccountDisabled)
	}

	sessionKey := uuid.NewString()
	pair, refreshHash, err := uc.newTokenPair(account.ID, sessionKey, account.TokenVersion, time.Now())
	if err != nil {
		return nil, nil, err
	}
	if _, err := uc.sessions.Create(ctx, &Session{
		AccountID:    account.ID,
		SessionKey:   sessionKey,
		TokenVersion: account.TokenVersion,
		TokenHash:    refreshHash,
		UserAgent:    strings.TrimSpace(input.UserAgent),
		ExpiresAt:    pair.RefreshExpiresAt,
	}); err != nil {
		return nil, nil, err
	}
	return &v1.LoginReply_Data{Account: toAccountInfo(account)}, pair, nil
}

func (uc *AuthUsecase) Refresh(ctx context.Context, refreshToken string) (*v1.RefreshReply_Data, *TokenPair, error) {
	now := time.Now()
	oldHash := authpkg.HashRefreshToken(refreshToken)
	session, err := uc.sessions.GetActiveByTokenHash(ctx, oldHash, now)
	if err != nil {
		return nil, nil, err
	}
	if session == nil {
		return nil, nil, httpErrors.E(ErrInvalidRefreshSession)
	}
	account, err := uc.accounts.GetByID(ctx, session.AccountID)
	if err != nil {
		return nil, nil, err
	}
	if account == nil {
		return nil, nil, httpErrors.E(ErrInvalidRefreshSession)
	}
	if account.Status != 1 {
		return nil, nil, httpErrors.E(ErrAccountDisabled)
	}
	if session.SessionKey == "" || session.TokenVersion != account.TokenVersion {
		return nil, nil, httpErrors.E(ErrInvalidRefreshSession)
	}

	pair, newHash, err := uc.newTokenPair(session.AccountID, session.SessionKey, session.TokenVersion, now)
	if err != nil {
		return nil, nil, err
	}
	if err := uc.sessions.Rotate(ctx, session.AccountID, oldHash, newHash, pair.RefreshExpiresAt); err != nil {
		if httpErr := httpErrors.FromError(err); httpErr != nil && httpErr.Code == httpErrors.ErrConflict.Code {
			return nil, nil, httpErrors.E(ErrInvalidRefreshSession)
		}
		return nil, nil, err
	}
	return &v1.RefreshReply_Data{}, pair, nil
}

func (uc *AuthUsecase) Logout(ctx context.Context, accountID int32, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" {
		return httpErrors.E(ErrInvalidRefreshSession)
	}
	err := uc.sessions.Revoke(ctx, accountID, authpkg.HashRefreshToken(refreshToken), time.Now().UTC())
	if err != nil {
		if httpErr := httpErrors.FromError(err); httpErr != nil && httpErr.Code == httpErrors.ErrConflict.Code {
			return nil
		}
		return err
	}
	return nil
}

func (uc *AuthUsecase) LogoutAll(ctx context.Context, accountID int32) error {
	return uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		if err := uc.accounts.IncrementTokenVersion(txCtx, accountID); err != nil {
			return err
		}
		return uc.sessions.RevokeAll(txCtx, accountID, time.Now().UTC())
	})
}

func (uc *AuthUsecase) GetAccount(ctx context.Context, accountID int32) (*v1.GetAccountReply_Data, error) {
	account, err := uc.accounts.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return &v1.GetAccountReply_Data{Account: toAccountInfo(account)}, nil
}

func (uc *AuthUsecase) ChangePassword(ctx context.Context, accountID int32, currentPassword string, newPassword string) error {
	return uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		account, err := uc.accounts.GetByID(txCtx, accountID)
		if err != nil {
			return err
		}
		if account == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		if err := authpkg.VerifyPassword(account.PasswordHash, currentPassword); err != nil {
			if errors.Is(err, authpkg.ErrPasswordMismatch) {
				return httpErrors.E(ErrCurrentPasswordMismatch)
			}
			return err
		}
		newHash, err := authpkg.HashPassword(newPassword)
		if err != nil {
			return err
		}
		changedAt := time.Now().UTC()
		if err := uc.accounts.UpdatePassword(txCtx, accountID, newHash, changedAt); err != nil {
			return err
		}
		if err := uc.accounts.IncrementTokenVersion(txCtx, accountID); err != nil {
			return err
		}
		return uc.sessions.RevokeAll(txCtx, accountID, changedAt)
	})
}

func (uc *AuthUsecase) newTokenPair(accountID int32, sessionKey string, tokenVersion uint64, now time.Time) (*TokenPair, string, error) {
	accessExpiresAt := now.Add(uc.options.AccessTTL)
	refreshExpiresAt := now.Add(uc.options.RefreshTTL)
	accessToken, err := authpkg.GenerateJWT(uc.options.JWTSecret, authpkg.JWTClaims{
		AccountID:    accountID,
		SessionKey:   sessionKey,
		TokenVersion: tokenVersion,
		ExpiresAt:    accessExpiresAt.Unix(),
	}, uc.options.AccessTTL)
	if err != nil {
		return nil, "", err
	}
	refreshToken, refreshHash, err := authpkg.NewRefreshToken()
	if err != nil {
		return nil, "", err
	}
	return &TokenPair{
		AccessToken:      accessToken,
		RefreshToken:     refreshToken,
		AccessExpiresAt:  accessExpiresAt,
		RefreshExpiresAt: refreshExpiresAt,
	}, refreshHash, nil
}

func toAccountInfo(account *Account) *v1.AccountInfo {
	if account == nil {
		return nil
	}
	return &v1.AccountInfo{
		Id:        account.ID,
		Username:  account.Username,
		Status:    account.Status,
		CreatedAt: formatTime(account.CreatedAt),
		UpdatedAt: formatTime(account.UpdatedAt),
	}
}
