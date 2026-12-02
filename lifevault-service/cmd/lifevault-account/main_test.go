package main

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"lifevault-service/internal/auth"
	"lifevault-service/internal/biz"

	"github.com/go-kratos/kratos/v2/log"
)

func TestSetPasswordCreatesAccountWithHash(t *testing.T) {
	deps := newTestDeps()
	cmd := newSetPasswordCommand(deps.accounts, deps.sessions, deps.tx, deps.logger)
	cmd.now = func() time.Time { return time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC) }
	cmd.passwordReader = &stubPasswordReader{values: []string{"correct horse battery staple", "correct horse battery staple"}}

	if err := cmd.run(context.Background(), setPasswordArgs{Username: " Owner "}); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	if deps.accounts.createCalls != 1 {
		t.Fatalf("Create() calls = %d, want 1", deps.accounts.createCalls)
	}
	if deps.accounts.created == nil {
		t.Fatal("expected created account payload")
	}
	if deps.accounts.created.PasswordHash == "correct horse battery staple" {
		t.Fatal("password stored as plaintext")
	}
	if err := auth.VerifyPassword(deps.accounts.created.PasswordHash, "correct horse battery staple"); err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}
	if deps.accounts.created.Username != "owner" {
		t.Fatalf("created username = %q, want normalized owner", deps.accounts.created.Username)
	}
}

func TestSetPasswordUpdatesExistingAccountAndRevokesSessions(t *testing.T) {
	deps := newTestDeps()
	deps.accounts.existing = &biz.Account{ID: 9, Username: "owner"}

	cmd := newSetPasswordCommand(deps.accounts, deps.sessions, deps.tx, deps.logger)
	cmd.now = func() time.Time { return time.Date(2026, 8, 31, 10, 0, 0, 0, time.UTC) }
	cmd.passwordReader = &stubPasswordReader{values: []string{"new password 123", "new password 123"}}

	if err := cmd.run(context.Background(), setPasswordArgs{Username: "owner"}); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	if deps.tx.calls != 1 {
		t.Fatalf("ExecTx() calls = %d, want 1", deps.tx.calls)
	}
	if deps.accounts.updateCalls != 1 {
		t.Fatalf("UpdatePassword() calls = %d, want 1", deps.accounts.updateCalls)
	}
	if deps.sessions.revokeAllCalls != 1 {
		t.Fatalf("RevokeAll() calls = %d, want 1", deps.sessions.revokeAllCalls)
	}
	if !deps.accounts.updateInsideTx || !deps.sessions.revokeInsideTx {
		t.Fatal("expected password update and revoke-all to run inside one transaction")
	}
}

func TestSetPasswordRejectsMismatch(t *testing.T) {
	deps := newTestDeps()
	cmd := newSetPasswordCommand(deps.accounts, deps.sessions, deps.tx, deps.logger)
	cmd.passwordReader = &stubPasswordReader{values: []string{"password-one", "password-two"}}

	err := cmd.run(context.Background(), setPasswordArgs{Username: "owner"})
	if err == nil {
		t.Fatal("run() error = nil, want mismatch validation error")
	}
	if deps.accounts.createCalls != 0 || deps.accounts.updateCalls != 0 || deps.sessions.revokeAllCalls != 0 {
		t.Fatal("repositories should not be called on mismatch")
	}
}

type testDeps struct {
	accounts *fakeAccountRepo
	sessions *fakeSessionRepo
	tx       *fakeTransaction
	logger   log.Logger
}

func newTestDeps() testDeps {
	return testDeps{
		accounts: &fakeAccountRepo{},
		sessions: &fakeSessionRepo{},
		tx:       &fakeTransaction{},
		logger:   log.NewStdLogger(&bytes.Buffer{}),
	}
}

type stubPasswordReader struct {
	values []string
	err    error
	index  int
}

func (s *stubPasswordReader) ReadPassword(string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if s.index >= len(s.values) {
		return "", errors.New("no password input")
	}
	value := s.values[s.index]
	s.index++
	return value, nil
}

type fakeTransaction struct {
	calls int
}

func (f *fakeTransaction) ExecTx(ctx context.Context, fn func(context.Context) error) error {
	f.calls++
	return fn(context.WithValue(ctx, testTxKey{}, true))
}

type fakeAccountRepo struct {
	existing       *biz.Account
	created        *biz.Account
	createCalls    int
	updateCalls    int
	updateInsideTx bool
}

func (f *fakeAccountRepo) GetByUsername(context.Context, string) (*biz.Account, error) {
	return f.existing, nil
}

func (f *fakeAccountRepo) GetByID(context.Context, int32) (*biz.Account, error) {
	return nil, nil
}

func (f *fakeAccountRepo) Create(_ context.Context, account *biz.Account) (*biz.Account, error) {
	f.createCalls++
	copied := *account
	copied.ID = 11
	f.created = &copied
	return &copied, nil
}

func (f *fakeAccountRepo) UpdatePassword(ctx context.Context, _ int32, passwordHash string, changedAt time.Time) error {
	f.updateCalls++
	f.updateInsideTx = ctx.Value(testTxKey{}) == true
	if passwordHash == "" || changedAt.IsZero() {
		return errors.New("missing update values")
	}
	return nil
}

func (f *fakeAccountRepo) IncrementTokenVersion(context.Context, int32) error { return nil }

type fakeSessionRepo struct {
	revokeAllCalls int
	revokeInsideTx bool
}

func (f *fakeSessionRepo) Create(context.Context, *biz.Session) (*biz.Session, error) {
	return nil, nil
}

func (f *fakeSessionRepo) GetActiveByTokenHash(context.Context, string, time.Time) (*biz.Session, error) {
	return nil, nil
}

func (f *fakeSessionRepo) GetActiveBySessionKey(context.Context, int32, string, uint64, time.Time) (*biz.Session, error) {
	return nil, nil
}

func (f *fakeSessionRepo) Rotate(context.Context, int32, string, string, time.Time) error {
	return nil
}

func (f *fakeSessionRepo) Revoke(context.Context, int32, string, time.Time) error {
	return nil
}

func (f *fakeSessionRepo) RevokeAll(ctx context.Context, _ int32, revokedAt time.Time) error {
	f.revokeAllCalls++
	f.revokeInsideTx = ctx.Value(testTxKey{}) == true
	if revokedAt.IsZero() {
		return errors.New("missing revokedAt")
	}
	return nil
}

func (f *fakeSessionRepo) Touch(context.Context, int32, time.Time) error {
	return nil
}

type testTxKey struct{}
