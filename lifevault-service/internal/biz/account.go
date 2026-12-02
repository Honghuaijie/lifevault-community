package biz

import (
	"context"
	"strings"
	"time"

	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
)

type Account struct {
	ID                int32
	Username          string
	PasswordHash      string
	Status            int32
	TokenVersion      uint64
	PasswordChangedAt time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type Session struct {
	ID           int32
	AccountID    int32
	SessionKey   string
	TokenVersion uint64
	TokenHash    string
	UserAgent    string
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type AccountRepo interface {
	GetByUsername(context.Context, string) (*Account, error)
	GetByID(context.Context, int32) (*Account, error)
	Create(context.Context, *Account) (*Account, error)
	UpdatePassword(context.Context, int32, string, time.Time) error
	IncrementTokenVersion(context.Context, int32) error
}

type SessionRepo interface {
	Create(context.Context, *Session) (*Session, error)
	GetActiveByTokenHash(context.Context, string, time.Time) (*Session, error)
	GetActiveBySessionKey(context.Context, int32, string, uint64, time.Time) (*Session, error)
	Rotate(context.Context, int32, string, string, time.Time) error
	Revoke(context.Context, int32, string, time.Time) error
	RevokeAll(context.Context, int32, time.Time) error
	Touch(context.Context, int32, time.Time) error
}

type AccountUsecase struct {
	accounts AccountRepo
	sessions SessionRepo
	tx       Transaction
	log      *log.Helper
}

func NewAccountUsecase(accounts AccountRepo, sessions SessionRepo, tx Transaction, logger log.Logger) *AccountUsecase {
	return &AccountUsecase{
		accounts: accounts,
		sessions: sessions,
		tx:       tx,
		log:      log.NewHelper(logger),
	}
}

func NormalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func (uc *AccountUsecase) SetPassword(ctx context.Context, username, passwordHash string, changedAt time.Time) error {
	normalizedUsername := NormalizeUsername(username)

	// 账号口令变更涉及账号表和会话表，必须放在同一个事务里提交。
	return uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		account, err := uc.accounts.GetByUsername(txCtx, normalizedUsername)
		if err != nil {
			return err
		}
		if account == nil {
			_, err = uc.accounts.Create(txCtx, &Account{
				Username:          normalizedUsername,
				PasswordHash:      passwordHash,
				Status:            1,
				TokenVersion:      1,
				PasswordChangedAt: changedAt,
			})
			return err
		}

		// 已存在账号时先更新密码时间戳，再批量注销旧会话，避免旧 refresh token 继续生效。
		if err := uc.accounts.UpdatePassword(txCtx, account.ID, passwordHash, changedAt); err != nil {
			return err
		}
		if err := uc.sessions.RevokeAll(txCtx, account.ID, changedAt); err != nil {
			if httpErr := httpErrors.FromError(err); httpErr != nil && httpErr.Code == httpErrors.ErrConflict.Code {
				return nil
			}
			return err
		}
		return nil
	})
}
