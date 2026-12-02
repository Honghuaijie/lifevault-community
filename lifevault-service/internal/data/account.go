package data

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type AccountRepo struct {
	data *Data
	log  *log.Helper
}

type SessionRepo struct {
	data *Data
	log  *log.Helper
}

func NewAccountRepo(data *Data, logger log.Logger) biz.AccountRepo {
	return &AccountRepo{
		data: data,
		log:  log.NewHelper(logger),
	}
}

func NewSessionRepo(data *Data, logger log.Logger) biz.SessionRepo {
	return &SessionRepo{
		data: data,
		log:  log.NewHelper(logger),
	}
}

func (r *AccountRepo) GetByUsername(ctx context.Context, username string) (*biz.Account, error) {
	var model Account
	err := r.data.DB(ctx).WithContext(ctx).
		Where("username = ?", biz.NormalizeUsername(username)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return toBizAccount(&model)
}

func (r *AccountRepo) GetByID(ctx context.Context, id int32) (*biz.Account, error) {
	var model Account
	err := r.data.DB(ctx).WithContext(ctx).First(&model, uint64(id)).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return toBizAccount(&model)
}

func (r *AccountRepo) Create(ctx context.Context, account *biz.Account) (*biz.Account, error) {
	model := &Account{
		Username:          biz.NormalizeUsername(account.Username),
		PasswordHash:      account.PasswordHash,
		Status:            account.Status,
		TokenVersion:      account.TokenVersion,
		PasswordChangedAt: account.PasswordChangedAt,
	}
	if err := r.data.DB(ctx).WithContext(ctx).Create(model).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizAccount(model)
}

func (r *AccountRepo) IncrementTokenVersion(ctx context.Context, id int32) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Account{}).
		Where("id = ?", uint64(id)).
		Update("token_version", gorm.Expr("token_version + 1"))
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	return nil
}

func (r *AccountRepo) UpdatePassword(ctx context.Context, id int32, passwordHash string, changedAt time.Time) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Account{}).
		Where("id = ?", uint64(id)).
		Updates(map[string]interface{}{
			"password_hash":       passwordHash,
			"password_changed_at": changedAt,
		})
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	return nil
}

func (r *SessionRepo) Create(ctx context.Context, session *biz.Session) (*biz.Session, error) {
	sessionKey := strings.TrimSpace(session.SessionKey)
	if sessionKey == "" {
		sessionKey = uuid.NewString()
	}
	tokenVersion := session.TokenVersion
	if tokenVersion == 0 {
		var account Account
		if err := r.data.DB(ctx).WithContext(ctx).Select("token_version").First(&account, uint64(session.AccountID)).Error; err != nil {
			return nil, convertRepoError(err)
		}
		tokenVersion = account.TokenVersion
	}
	model := &AuthSession{
		SessionKey:   sessionKey,
		AccountID:    uint64(session.AccountID),
		TokenVersion: tokenVersion,
		TokenHash:    session.TokenHash,
		UserAgent:    session.UserAgent,
		ExpiresAt:    session.ExpiresAt,
		RevokedAt:    session.RevokedAt,
	}
	if err := r.data.DB(ctx).WithContext(ctx).Create(model).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizSession(model)
}

func (r *SessionRepo) GetActiveBySessionKey(ctx context.Context, accountID int32, sessionKey string, tokenVersion uint64, now time.Time) (*biz.Session, error) {
	var model AuthSession
	err := r.data.DB(ctx).WithContext(ctx).
		Where("account_id = ? AND session_key = ? AND token_version = ? AND revoked_at IS NULL AND expires_at > ?", uint64(accountID), sessionKey, tokenVersion, now).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return toBizSession(&model)
}

func (r *SessionRepo) GetActiveByTokenHash(ctx context.Context, tokenHash string, now time.Time) (*biz.Session, error) {
	var model AuthSession
	err := r.data.DB(ctx).WithContext(ctx).
		Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", tokenHash, now).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return toBizSession(&model)
}

func (r *SessionRepo) Rotate(ctx context.Context, accountID int32, oldTokenHash string, newTokenHash string, expiresAt time.Time) error {
	return r.data.execInTx(ctx, func(txCtx context.Context) error {
		now := time.Now().UTC()
		var previous AuthSession
		if err := r.data.DB(txCtx).WithContext(txCtx).
			Where("account_id = ? AND token_hash = ? AND revoked_at IS NULL", uint64(accountID), oldTokenHash).
			First(&previous).Error; err != nil {
			if isNotFound(err) {
				return httpErrors.E(httpErrors.ErrConflict)
			}
			return convertRepoError(err)
		}

		update := r.data.DB(txCtx).WithContext(txCtx).
			Model(&AuthSession{}).
			Where("account_id = ? AND token_hash = ? AND revoked_at IS NULL", uint64(accountID), oldTokenHash).
			Update("revoked_at", now)
		if update.Error != nil {
			return convertRepoError(update.Error)
		}
		if update.RowsAffected == 0 {
			return httpErrors.E(httpErrors.ErrConflict)
		}

		model := &AuthSession{
			SessionKey:   previous.SessionKey,
			AccountID:    uint64(accountID),
			TokenVersion: previous.TokenVersion,
			TokenHash:    newTokenHash,
			UserAgent:    previous.UserAgent,
			ExpiresAt:    expiresAt,
		}
		if err := r.data.DB(txCtx).WithContext(txCtx).Create(model).Error; err != nil {
			return convertRepoError(err)
		}
		return nil
	})
}

func (r *SessionRepo) Revoke(ctx context.Context, accountID int32, tokenHash string, revokedAt time.Time) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&AuthSession{}).
		Where("account_id = ? AND token_hash = ? AND revoked_at IS NULL", uint64(accountID), tokenHash).
		Update("revoked_at", revokedAt)
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return httpErrors.E(httpErrors.ErrConflict)
	}
	return nil
}

func (r *SessionRepo) RevokeAll(ctx context.Context, accountID int32, revokedAt time.Time) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&AuthSession{}).
		Where("account_id = ? AND revoked_at IS NULL", uint64(accountID)).
		Update("revoked_at", revokedAt)
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	return nil
}

func (r *SessionRepo) Touch(ctx context.Context, id int32, expiresAt time.Time) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&AuthSession{}).
		Where("id = ? AND revoked_at IS NULL", uint64(id)).
		Update("expires_at", expiresAt)
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return httpErrors.E(httpErrors.ErrConflict)
	}
	return nil
}

func toBizAccount(model *Account) (*biz.Account, error) {
	if model == nil {
		return nil, nil
	}
	id, err := narrowUint64ToInt32(model.ID, "account.id")
	if err != nil {
		return nil, err
	}
	return &biz.Account{
		ID:                id,
		Username:          model.Username,
		PasswordHash:      model.PasswordHash,
		Status:            model.Status,
		TokenVersion:      model.TokenVersion,
		PasswordChangedAt: model.PasswordChangedAt,
		CreatedAt:         model.CreatedAt,
		UpdatedAt:         model.UpdatedAt,
	}, nil
}

func toBizSession(model *AuthSession) (*biz.Session, error) {
	if model == nil {
		return nil, nil
	}
	id, err := narrowUint64ToInt32(model.ID, "auth_session.id")
	if err != nil {
		return nil, err
	}
	accountID, err := narrowUint64ToInt32(model.AccountID, "auth_session.account_id")
	if err != nil {
		return nil, err
	}
	return &biz.Session{
		ID:           id,
		AccountID:    accountID,
		SessionKey:   model.SessionKey,
		TokenVersion: model.TokenVersion,
		TokenHash:    model.TokenHash,
		UserAgent:    model.UserAgent,
		ExpiresAt:    model.ExpiresAt,
		RevokedAt:    model.RevokedAt,
		CreatedAt:    model.CreatedAt,
		UpdatedAt:    model.UpdatedAt,
	}, nil
}

func convertRepoError(err error) error {
	if err == nil {
		return nil
	}
	if isDuplicateError(err) {
		return httpErrors.E(httpErrors.ErrDuplicate)
	}
	return err
}

func isDuplicateError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate entry") || strings.Contains(msg, "unique constraint")
}

func narrowUint64ToInt32(value uint64, field string) (int32, error) {
	if value > math.MaxInt32 {
		return 0, httpErrors.EWithMessage(httpErrors.ErrInternal, field+" exceeds int32 range")
	}
	return int32(value), nil
}
