package data

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestSessionRepoRejectsExpiredOrRevoked(t *testing.T) {
	repos := newAccountTestRepos(t)

	account, err := repos.accountRepo.Create(context.Background(), &biz.Account{
		Username:          "session-owner",
		PasswordHash:      "hash-1",
		Status:            1,
		PasswordChangedAt: time.Date(2026, 8, 31, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	now := time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)
	active, err := repos.sessionRepo.Create(context.Background(), &biz.Session{
		AccountID: account.ID,
		TokenHash: "token-active",
		UserAgent: "ios",
		ExpiresAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("create active session: %v", err)
	}
	if _, err := repos.sessionRepo.Create(context.Background(), &biz.Session{
		AccountID: account.ID,
		TokenHash: "token-expired",
		UserAgent: "android",
		ExpiresAt: now.Add(-time.Minute),
	}); err != nil {
		t.Fatalf("create expired session: %v", err)
	}
	revoked, err := repos.sessionRepo.Create(context.Background(), &biz.Session{
		AccountID: account.ID,
		TokenHash: "token-revoked",
		UserAgent: "web",
		ExpiresAt: now.Add(2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("create revoked session: %v", err)
	}
	if err := repos.sessionRepo.Revoke(context.Background(), revoked.AccountID, revoked.TokenHash, now); err != nil {
		t.Fatalf("revoke session: %v", err)
	}

	gotActive, err := repos.sessionRepo.GetActiveByTokenHash(context.Background(), active.TokenHash, now)
	if err != nil {
		t.Fatalf("get active session: %v", err)
	}
	if gotActive == nil || gotActive.TokenHash != active.TokenHash {
		t.Fatalf("expected active session, got %+v", gotActive)
	}

	gotExpired, err := repos.sessionRepo.GetActiveByTokenHash(context.Background(), "token-expired", now)
	if err != nil {
		t.Fatalf("get expired session: %v", err)
	}
	if gotExpired != nil {
		t.Fatalf("expected expired session to be filtered out, got %+v", gotExpired)
	}

	gotRevoked, err := repos.sessionRepo.GetActiveByTokenHash(context.Background(), "token-revoked", now)
	if err != nil {
		t.Fatalf("get revoked session: %v", err)
	}
	if gotRevoked != nil {
		t.Fatalf("expected revoked session to be filtered out, got %+v", gotRevoked)
	}
}

func TestSessionRepoRotateIsAtomic(t *testing.T) {
	repos := newAccountTestRepos(t)

	account, err := repos.accountRepo.Create(context.Background(), &biz.Account{
		Username:          "rotate-owner",
		PasswordHash:      "hash-2",
		Status:            1,
		PasswordChangedAt: time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	now := time.Date(2026, 8, 31, 13, 0, 0, 0, time.UTC)
	original, err := repos.sessionRepo.Create(context.Background(), &biz.Session{
		AccountID: account.ID,
		TokenHash: "rotate-old",
		UserAgent: "chrome",
		ExpiresAt: now.Add(90 * time.Minute),
	})
	if err != nil {
		t.Fatalf("create original session: %v", err)
	}

	if err := repos.sessionRepo.Rotate(context.Background(), original.AccountID, original.TokenHash, "rotate-new", now.Add(2*time.Hour)); err != nil {
		t.Fatalf("rotate session: %v", err)
	}

	var oldModel AuthSession
	if err := repos.data.DB(context.Background()).WithContext(context.Background()).
		Where("token_hash = ?", original.TokenHash).
		First(&oldModel).Error; err != nil {
		t.Fatalf("load rotated old session: %v", err)
	}
	if oldModel.RevokedAt == nil {
		t.Fatal("expected old session to be revoked after rotate")
	}

	newSession, err := repos.sessionRepo.GetActiveByTokenHash(context.Background(), "rotate-new", now)
	if err != nil {
		t.Fatalf("get rotated new session: %v", err)
	}
	if newSession == nil || newSession.TokenHash != "rotate-new" {
		t.Fatalf("expected new active session, got %+v", newSession)
	}

	conflictSource, err := repos.sessionRepo.Create(context.Background(), &biz.Session{
		AccountID: account.ID,
		TokenHash: "rotate-conflict-old",
		UserAgent: "safari",
		ExpiresAt: now.Add(90 * time.Minute),
	})
	if err != nil {
		t.Fatalf("create conflict source session: %v", err)
	}
	if _, err := repos.sessionRepo.Create(context.Background(), &biz.Session{
		AccountID: account.ID,
		TokenHash: "rotate-conflict-new",
		UserAgent: "existing",
		ExpiresAt: now.Add(3 * time.Hour),
	}); err != nil {
		t.Fatalf("seed conflicting target session: %v", err)
	}

	err = repos.sessionRepo.Rotate(context.Background(), conflictSource.AccountID, conflictSource.TokenHash, "rotate-conflict-new", now.Add(4*time.Hour))
	if err == nil {
		t.Fatal("expected rotate conflict error, got nil")
	}
	dupErr := httpErrors.FromError(err)
	if dupErr == nil || dupErr.Code != httpErrors.ErrDuplicate.Code {
		t.Fatalf("expected duplicate error, got %+v", dupErr)
	}

	var conflictModel AuthSession
	if err := repos.data.DB(context.Background()).WithContext(context.Background()).
		Where("token_hash = ?", conflictSource.TokenHash).
		First(&conflictModel).Error; err != nil {
		t.Fatalf("load conflict source session: %v", err)
	}
	if conflictModel.RevokedAt != nil {
		t.Fatalf("expected rollback to keep old session active, got revoked_at=%v", conflictModel.RevokedAt)
	}
}

func TestSessionRepoRevokeAllIsIdempotent(t *testing.T) {
	repos := newAccountTestRepos(t)

	account, err := repos.accountRepo.Create(context.Background(), &biz.Account{
		Username:          "revoke-owner",
		PasswordHash:      "hash-5",
		Status:            1,
		PasswordChangedAt: time.Date(2026, 8, 31, 11, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	now := time.Date(2026, 8, 31, 14, 0, 0, 0, time.UTC)
	if err := repos.sessionRepo.RevokeAll(context.Background(), account.ID, now); err != nil {
		t.Fatalf("RevokeAll() without active sessions error = %v, want nil", err)
	}
}

func TestAccountRepoUsernameIsUnique(t *testing.T) {
	repos := newAccountTestRepos(t)

	now := time.Date(2026, 8, 31, 8, 0, 0, 0, time.UTC)
	first, err := repos.accountRepo.Create(context.Background(), &biz.Account{
		Username:          "  Alice  ",
		PasswordHash:      "hash-3",
		Status:            1,
		PasswordChangedAt: now,
	})
	if err != nil {
		t.Fatalf("create first account: %v", err)
	}
	if first.Username != "alice" {
		t.Fatalf("expected normalized username, got %q", first.Username)
	}

	_, err = repos.accountRepo.Create(context.Background(), &biz.Account{
		Username:          "ALICE",
		PasswordHash:      "hash-4",
		Status:            1,
		PasswordChangedAt: now.Add(time.Minute),
	})
	if err == nil {
		t.Fatal("expected duplicate username error, got nil")
	}
	dupErr := httpErrors.FromError(err)
	if dupErr == nil || dupErr.Code != httpErrors.ErrDuplicate.Code {
		t.Fatalf("expected duplicate error, got %+v", dupErr)
	}
}

func TestRequireSafeTestDatabaseName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		dbName  string
		wantErr bool
	}{
		{name: "reject empty", dbName: "", wantErr: true},
		{name: "reject prod-like", dbName: "lifevault", wantErr: true},
		{name: "reject dev-like", dbName: "lifevault_dev", wantErr: true},
		{name: "accept suffix", dbName: "lifevault_test"},
		{name: "accept prefix", dbName: "test_lifevault"},
		{name: "accept infix", dbName: "lifevault_test_ci"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := requireSafeTestDatabaseName(tc.dbName)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got nil", tc.dbName)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected %q to be accepted, got %v", tc.dbName, err)
			}
		})
	}
}

func TestToBizAccountRejectsOverflowID(t *testing.T) {
	t.Parallel()

	account, err := toBizAccount(&Account{ID: math.MaxInt32})
	if err != nil {
		t.Fatalf("expected max int32 id to pass, got %v", err)
	}
	if account.ID != math.MaxInt32 {
		t.Fatalf("unexpected account id: got %d want %d", account.ID, math.MaxInt32)
	}

	_, err = toBizAccount(&Account{ID: math.MaxInt32 + 1})
	if err == nil {
		t.Fatal("expected overflow error, got nil")
	}
	overflowErr := httpErrors.FromError(err)
	if overflowErr == nil || overflowErr.Code != httpErrors.ErrInternal.Code {
		t.Fatalf("expected internal overflow error, got %+v", overflowErr)
	}
}

func TestToBizSessionRejectsOverflowID(t *testing.T) {
	t.Parallel()

	session, err := toBizSession(&AuthSession{
		ID:        math.MaxInt32,
		AccountID: math.MaxInt32,
	})
	if err != nil {
		t.Fatalf("expected max int32 ids to pass, got %v", err)
	}
	if session.ID != math.MaxInt32 {
		t.Fatalf("unexpected session id: got %d want %d", session.ID, math.MaxInt32)
	}
	if session.AccountID != math.MaxInt32 {
		t.Fatalf("unexpected session account id: got %d want %d", session.AccountID, math.MaxInt32)
	}

	_, err = toBizSession(&AuthSession{ID: math.MaxInt32 + 1})
	if err == nil {
		t.Fatal("expected overflow id error, got nil")
	}
	idErr := httpErrors.FromError(err)
	if idErr == nil || idErr.Code != httpErrors.ErrInternal.Code {
		t.Fatalf("expected internal overflow error for session id, got %+v", idErr)
	}

	_, err = toBizSession(&AuthSession{ID: 1, AccountID: math.MaxInt32 + 1})
	if err == nil {
		t.Fatal("expected overflow account id error, got nil")
	}
	accountErr := httpErrors.FromError(err)
	if accountErr == nil || accountErr.Code != httpErrors.ErrInternal.Code {
		t.Fatalf("expected internal overflow error for account id, got %+v", accountErr)
	}
}

type accountTestRepos struct {
	data        *Data
	accountRepo biz.AccountRepo
	sessionRepo biz.SessionRepo
}

func newAccountTestRepos(t *testing.T) *accountTestRepos {
	t.Helper()

	db := openAccountTestDB(t)
	logger := log.NewStdLogger(io.Discard)
	data := &Data{
		log: log.NewHelper(logger),
		db:  db,
	}
	resetAccountTestTables(t, data)

	return &accountTestRepos{
		data:        data,
		accountRepo: NewAccountRepo(data, logger),
		sessionRepo: NewSessionRepo(data, logger),
	}
}

func openAccountTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	driver := os.Getenv("TEST_DB_DRIVER")
	source := os.Getenv("TEST_DB_SOURCE")
	host := os.Getenv("TEST_DB_HOST")
	port := os.Getenv("TEST_DB_PORT")
	user := os.Getenv("TEST_DB_USER")
	password := os.Getenv("TEST_DB_PASSWORD")
	name := os.Getenv("TEST_DB_NAME")

	dsn := ""
	switch {
	case strings.TrimSpace(source) != "":
		if driver != "" && driver != "mysql" {
			t.Fatalf("unsupported TEST_DB_DRIVER %q, want mysql", driver)
		}
		name = testDBNameFromSource(source)
		if name == "" {
			t.Fatalf("parse TEST_DB_SOURCE: missing database name")
		}
		dsn = source
	case host != "" && port != "" && user != "" && password != "" && name != "":
		dsn = fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=UTC", user, password, host, port, name)
	default:
		t.Skip("skip mysql integration test: TEST_DB_SOURCE or TEST_DB_HOST/TEST_DB_PORT/TEST_DB_USER/TEST_DB_PASSWORD/TEST_DB_NAME must be set")
	}
	if err := requireSafeTestDatabaseName(name); err != nil {
		t.Fatalf("refuse mysql integration test against unsafe database name %q: %v", name, err)
	}

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := db.AutoMigrate(&Account{}, &AuthSession{}, &Plan{}, &Event{}); err != nil {
		t.Fatalf("auto migrate test tables: %v", err)
	}
	return db
}

func testDBNameFromSource(source string) string {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" {
		return ""
	}
	withoutQuery := trimmed
	if idx := strings.Index(withoutQuery, "?"); idx >= 0 {
		withoutQuery = withoutQuery[:idx]
	}
	slash := strings.LastIndex(withoutQuery, "/")
	if slash < 0 || slash == len(withoutQuery)-1 {
		return ""
	}
	return withoutQuery[slash+1:]
}

func resetAccountTestTables(t *testing.T, data *Data) {
	t.Helper()

	if err := data.db.WithContext(context.Background()).Exec("DELETE FROM auth_sessions").Error; err != nil {
		t.Fatalf("clear auth_sessions: %v", err)
	}
	if err := data.db.WithContext(context.Background()).Exec("DELETE FROM accounts").Error; err != nil {
		t.Fatalf("clear accounts: %v", err)
	}
}

func requireSafeTestDatabaseName(name string) error {
	if name == "" {
		return fmt.Errorf("test database name is empty")
	}
	if strings.HasPrefix(name, "test_") || strings.HasSuffix(name, "_test") || strings.Contains(name, "_test_") {
		return nil
	}
	return fmt.Errorf("database name must start with test_, end with _test, or contain _test_")
}
