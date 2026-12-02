package biz

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"lifevault-service/internal/auth"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
)

type authAccountRepoFake struct {
	byID       map[int32]*Account
	byUsername map[string]*Account
}

func newAuthAccountRepoFake(accounts ...*Account) *authAccountRepoFake {
	repo := &authAccountRepoFake{
		byID:       map[int32]*Account{},
		byUsername: map[string]*Account{},
	}
	for _, account := range accounts {
		repo.put(account)
	}
	return repo
}

func (r *authAccountRepoFake) put(account *Account) {
	copied := *account
	normalizedUsername := NormalizeUsername(account.Username)
	copied.Username = normalizedUsername
	r.byID[copied.ID] = &copied
	r.byUsername[normalizedUsername] = &copied
}

func (r *authAccountRepoFake) GetByUsername(_ context.Context, username string) (*Account, error) {
	account := r.byUsername[NormalizeUsername(username)]
	if account == nil {
		return nil, nil
	}
	copied := *account
	return &copied, nil
}

func (r *authAccountRepoFake) GetByID(_ context.Context, id int32) (*Account, error) {
	account := r.byID[id]
	if account == nil {
		return nil, nil
	}
	copied := *account
	return &copied, nil
}

func (r *authAccountRepoFake) Create(_ context.Context, account *Account) (*Account, error) {
	r.put(account)
	return account, nil
}

func (r *authAccountRepoFake) UpdatePassword(_ context.Context, id int32, passwordHash string, changedAt time.Time) error {
	account := r.byID[id]
	if account == nil {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	account.PasswordHash = passwordHash
	account.PasswordChangedAt = changedAt
	return nil
}

func (r *authAccountRepoFake) IncrementTokenVersion(_ context.Context, id int32) error {
	account := r.byID[id]
	if account == nil {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	account.TokenVersion++
	return nil
}

func (r *authAccountRepoFake) snapshot() map[int32]*Account {
	copied := make(map[int32]*Account, len(r.byID))
	for id, account := range r.byID {
		accountCopy := *account
		copied[id] = &accountCopy
	}
	return copied
}

func (r *authAccountRepoFake) restore(snapshot map[int32]*Account) {
	r.byID = snapshot
	r.byUsername = map[string]*Account{}
	for _, account := range r.byID {
		r.byUsername[NormalizeUsername(account.Username)] = account
	}
}

type authSessionRepoFake struct {
	sessions        []*Session
	revokeAllErr    error
	nextSessionID   int32
	rotatedOldHash  string
	rotatedNewHash  string
	revokedAllAt    *time.Time
	revokedAllCount int
}

func (r *authSessionRepoFake) Create(_ context.Context, session *Session) (*Session, error) {
	r.nextSessionID++
	copied := *session
	copied.ID = r.nextSessionID
	r.sessions = append(r.sessions, &copied)
	return &copied, nil
}

func (r *authSessionRepoFake) GetActiveByTokenHash(_ context.Context, tokenHash string, now time.Time) (*Session, error) {
	for _, session := range r.sessions {
		if session.TokenHash == tokenHash && session.RevokedAt == nil && session.ExpiresAt.After(now) {
			copied := *session
			return &copied, nil
		}
	}
	return nil, nil
}

func (r *authSessionRepoFake) GetActiveBySessionKey(_ context.Context, accountID int32, sessionKey string, tokenVersion uint64, now time.Time) (*Session, error) {
	for _, session := range r.sessions {
		if session.AccountID == accountID && session.SessionKey == sessionKey && session.TokenVersion == tokenVersion && session.RevokedAt == nil && session.ExpiresAt.After(now) {
			copied := *session
			return &copied, nil
		}
	}
	return nil, nil
}

func (r *authSessionRepoFake) Rotate(_ context.Context, accountID int32, oldTokenHash string, newTokenHash string, expiresAt time.Time) error {
	for _, session := range r.sessions {
		if session.AccountID == accountID && session.TokenHash == oldTokenHash && session.RevokedAt == nil {
			now := time.Now().UTC()
			session.RevokedAt = &now
			r.rotatedOldHash = oldTokenHash
			r.rotatedNewHash = newTokenHash
			_, err := r.Create(context.Background(), &Session{
				AccountID:    accountID,
				SessionKey:   session.SessionKey,
				TokenVersion: session.TokenVersion,
				TokenHash:    newTokenHash,
				UserAgent:    session.UserAgent,
				ExpiresAt:    expiresAt,
			})
			return err
		}
	}
	return httpErrors.E(httpErrors.ErrConflict)
}

func (r *authSessionRepoFake) Revoke(_ context.Context, accountID int32, tokenHash string, revokedAt time.Time) error {
	for _, session := range r.sessions {
		if session.AccountID == accountID && session.TokenHash == tokenHash && session.RevokedAt == nil {
			session.RevokedAt = &revokedAt
			return nil
		}
	}
	return httpErrors.E(httpErrors.ErrConflict)
}

func (r *authSessionRepoFake) RevokeAll(_ context.Context, accountID int32, revokedAt time.Time) error {
	if r.revokeAllErr != nil {
		return r.revokeAllErr
	}
	for _, session := range r.sessions {
		if session.AccountID == accountID && session.RevokedAt == nil {
			revokedAtCopy := revokedAt
			session.RevokedAt = &revokedAtCopy
			r.revokedAllCount++
		}
	}
	r.revokedAllAt = &revokedAt
	return nil
}

func (r *authSessionRepoFake) Touch(context.Context, int32, time.Time) error {
	return nil
}

func (r *authSessionRepoFake) snapshot() []*Session {
	copied := make([]*Session, 0, len(r.sessions))
	for _, session := range r.sessions {
		sessionCopy := *session
		if session.RevokedAt != nil {
			revokedAt := *session.RevokedAt
			sessionCopy.RevokedAt = &revokedAt
		}
		copied = append(copied, &sessionCopy)
	}
	return copied
}

func (r *authSessionRepoFake) restore(snapshot []*Session) {
	r.sessions = snapshot
}

type authTxFake struct {
	accounts *authAccountRepoFake
	sessions *authSessionRepoFake
}

func (tx authTxFake) ExecTx(ctx context.Context, fn func(context.Context) error) error {
	accountSnapshot := tx.accounts.snapshot()
	sessionSnapshot := tx.sessions.snapshot()
	if err := fn(ctx); err != nil {
		tx.accounts.restore(accountSnapshot)
		tx.sessions.restore(sessionSnapshot)
		return err
	}
	return nil
}

func newAuthUsecaseForTest(accounts *authAccountRepoFake, sessions *authSessionRepoFake) *AuthUsecase {
	return NewAuthUsecase(accounts, sessions, authTxFake{accounts: accounts, sessions: sessions}, AuthOptions{
		JWTSecret:  "test-secret",
		AccessTTL:  time.Minute,
		RefreshTTL: time.Hour,
	}, log.NewStdLogger(io.Discard))
}

func newAccountForAuthTest(t *testing.T, id int32, username string, password string) *Account {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	return &Account{
		ID:                id,
		Username:          username,
		PasswordHash:      hash,
		Status:            1,
		TokenVersion:      1,
		PasswordChangedAt: time.Now().Add(-time.Hour),
		CreatedAt:         time.Now().Add(-time.Hour),
		UpdatedAt:         time.Now().Add(-time.Hour),
	}
}

func TestAuthUsecaseLoginRejectsWrongPassword(t *testing.T) {
	accounts := newAuthAccountRepoFake(newAccountForAuthTest(t, 1, "alice", "correct-password"))
	sessions := &authSessionRepoFake{}
	uc := newAuthUsecaseForTest(accounts, sessions)

	_, _, unknownErr := uc.Login(context.Background(), &LoginInput{
		Username: "missing",
		Password: "any-password",
	})
	_, _, wrongErr := uc.Login(context.Background(), &LoginInput{
		Username: "alice",
		Password: "wrong-password",
	})

	unknownHTTP := httpErrors.FromError(unknownErr)
	wrongHTTP := httpErrors.FromError(wrongErr)
	if unknownHTTP == nil || wrongHTTP == nil {
		t.Fatalf("expected structured errors, got unknown=%v wrong=%v", unknownErr, wrongErr)
	}
	if unknownHTTP.Code != ErrInvalidCredentials.Code {
		t.Fatalf("unknown username code: got %d want %d", unknownHTTP.Code, ErrInvalidCredentials.Code)
	}
	if wrongHTTP.Code != ErrInvalidCredentials.Code {
		t.Fatalf("wrong password code: got %d want %d", wrongHTTP.Code, ErrInvalidCredentials.Code)
	}
	if unknownHTTP.Message != wrongHTTP.Message {
		t.Fatalf("public messages differ: unknown=%q wrong=%q", unknownHTTP.Message, wrongHTTP.Message)
	}
}

func TestAuthUsecaseLoginCreatesHashedRefreshSession(t *testing.T) {
	accounts := newAuthAccountRepoFake(newAccountForAuthTest(t, 7, "alice", "correct-password"))
	sessions := &authSessionRepoFake{}
	uc := newAuthUsecaseForTest(accounts, sessions)

	data, pair, err := uc.Login(context.Background(), &LoginInput{
		Username:  " Alice ",
		Password:  "correct-password",
		UserAgent: "unit-test",
	})

	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if data == nil || data.Account == nil || data.Account.Id != 7 {
		t.Fatalf("expected account data for id 7, got %+v", data)
	}
	if pair == nil || pair.RefreshToken == "" || pair.AccessToken == "" {
		t.Fatalf("expected token pair, got %+v", pair)
	}
	if len(sessions.sessions) != 1 {
		t.Fatalf("session count: got %d want 1", len(sessions.sessions))
	}
	stored := sessions.sessions[0]
	if stored.TokenHash != auth.HashRefreshToken(pair.RefreshToken) {
		t.Fatalf("stored refresh hash does not verify raw token")
	}
	if stored.TokenHash == pair.RefreshToken {
		t.Fatalf("refresh token stored in plaintext")
	}
	if stored.UserAgent != "unit-test" {
		t.Fatalf("user agent: got %q want %q", stored.UserAgent, "unit-test")
	}
}

func TestAuthUsecaseRefreshRotatesToken(t *testing.T) {
	account := newAccountForAuthTest(t, 7, "alice", "correct-password")
	accounts := newAuthAccountRepoFake(account)
	sessions := &authSessionRepoFake{}
	uc := newAuthUsecaseForTest(accounts, sessions)

	_, firstPair, err := uc.Login(context.Background(), &LoginInput{Username: "alice", Password: "correct-password"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	_, secondPair, err := uc.Refresh(context.Background(), firstPair.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if secondPair == nil || secondPair.RefreshToken == "" {
		t.Fatalf("expected rotated refresh token, got %+v", secondPair)
	}
	if secondPair.RefreshToken == firstPair.RefreshToken {
		t.Fatalf("refresh token was not rotated")
	}
	if sessions.rotatedOldHash != auth.HashRefreshToken(firstPair.RefreshToken) {
		t.Fatalf("old hash not revoked during rotate")
	}
	if sessions.rotatedNewHash != auth.HashRefreshToken(secondPair.RefreshToken) {
		t.Fatalf("new hash not persisted during rotate")
	}

	_, _, secondUseErr := uc.Refresh(context.Background(), firstPair.RefreshToken)
	if secondUseErr == nil {
		t.Fatal("expected second use of old refresh token to fail")
	}
	secondUseHTTP := httpErrors.FromError(secondUseErr)
	if secondUseHTTP == nil || secondUseHTTP.Code != ErrInvalidRefreshSession.Code {
		t.Fatalf("second use error: got %+v want code %d", secondUseHTTP, ErrInvalidRefreshSession.Code)
	}
}

func TestAuthUsecaseChangePasswordRevokesAllSessions(t *testing.T) {
	account := newAccountForAuthTest(t, 7, "alice", "old-password")
	accounts := newAuthAccountRepoFake(account)
	sessions := &authSessionRepoFake{}
	uc := newAuthUsecaseForTest(accounts, sessions)
	_, firstPair, err := uc.Login(context.Background(), &LoginInput{Username: "alice", Password: "old-password"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	originalHash := accounts.byID[7].PasswordHash

	err = uc.ChangePassword(context.Background(), 7, "old-password", "new-password")
	if err != nil {
		t.Fatalf("change password: %v", err)
	}
	if err := auth.VerifyPassword(accounts.byID[7].PasswordHash, "new-password"); err != nil {
		t.Fatalf("new password was not persisted: %v", err)
	}
	if accounts.byID[7].PasswordHash == originalHash {
		t.Fatalf("password hash did not change")
	}
	if sessions.sessions[0].RevokedAt == nil || sessions.revokedAllCount != 1 {
		t.Fatalf("existing sessions were not revoked: %+v", sessions.sessions)
	}
	claims, err := auth.ParseJWT("test-secret", firstPair.AccessToken)
	if err != nil {
		t.Fatalf("parse original access token: %v", err)
	}
	if err := uc.CheckActiveAccessToken(context.Background(), claims.AccountID, claims.SessionKey, claims.TokenVersion); httpErrors.FromError(err) == nil {
		t.Fatal("password change left the old access token active")
	}

	accounts.byID[7].PasswordHash = originalHash
	accounts.byID[7].TokenVersion = 1
	accounts.byUsername["alice"].PasswordHash = originalHash
	accounts.byUsername["alice"].TokenVersion = 1
	sessions.sessions[0].RevokedAt = nil
	sessions.revokeAllErr = errors.New("forced revoke failure")

	err = uc.ChangePassword(context.Background(), 7, "old-password", "new-password")
	if err == nil {
		t.Fatal("expected revoke failure")
	}
	if err := auth.VerifyPassword(accounts.byID[7].PasswordHash, "old-password"); err != nil {
		t.Fatalf("password update was not rolled back: %v", err)
	}
	if sessions.sessions[0].RevokedAt != nil {
		t.Fatalf("session revoke was not rolled back")
	}

	_, _, refreshErr := uc.Refresh(context.Background(), firstPair.RefreshToken)
	if refreshErr != nil {
		t.Fatalf("old refresh token should survive rolled-back change password, got %v", refreshErr)
	}
}

func TestAuthUsecaseLogoutAllInvalidatesAccessTokens(t *testing.T) {
	accounts := newAuthAccountRepoFake(newAccountForAuthTest(t, 7, "alice", "old-password"))
	sessions := &authSessionRepoFake{}
	uc := newAuthUsecaseForTest(accounts, sessions)
	_, pair, err := uc.Login(context.Background(), &LoginInput{Username: "alice", Password: "old-password"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	claims, err := auth.ParseJWT("test-secret", pair.AccessToken)
	if err != nil {
		t.Fatalf("parse access token: %v", err)
	}
	if err := uc.CheckActiveAccessToken(context.Background(), claims.AccountID, claims.SessionKey, claims.TokenVersion); err != nil {
		t.Fatalf("new access token should be active: %v", err)
	}
	if err := uc.LogoutAll(context.Background(), claims.AccountID); err != nil {
		t.Fatalf("logout all: %v", err)
	}
	if err := uc.CheckActiveAccessToken(context.Background(), claims.AccountID, claims.SessionKey, claims.TokenVersion); httpErrors.FromError(err) == nil {
		t.Fatal("logout all left the old access token active")
	}
}
