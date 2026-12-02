package migrations

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	goMySQL "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestEmbeddedMigrationsAreOrderedAndIdempotent(t *testing.T) {
	items, err := embeddedMigrations()
	if err != nil {
		t.Fatalf("load embedded migrations: %v", err)
	}
	if len(items) < len(knownTables) {
		t.Fatalf("migration count=%d want at least %d", len(items), len(knownTables))
	}
	for i, item := range items {
		wantVersion := uint64(i + 1)
		if item.Version != wantVersion {
			t.Fatalf("migration %s version=%d want=%d", item.Name, item.Version, wantVersion)
		}
		if item.Sum == "" || len(item.Sum) != 64 {
			t.Fatalf("migration %s has invalid checksum %q", item.Name, item.Sum)
		}
		prefix := strings.TrimSpace(item.SQL)
		if item.Version <= uint64(len(knownTables)) && !strings.HasPrefix(prefix, "CREATE TABLE IF NOT EXISTS ") {
			t.Fatalf("baseline migration %s must create a table", item.Name)
		}
		if item.Version > uint64(len(knownTables)) && !strings.HasPrefix(prefix, "ALTER TABLE ") {
			t.Fatalf("schema evolution migration %s must alter an existing table", item.Name)
		}
	}
}

func TestFindMigrationByVersion(t *testing.T) {
	items, err := embeddedMigrations()
	if err != nil {
		t.Fatalf("load embedded migrations: %v", err)
	}
	item, ok := findMigration(items, 4)
	if !ok || item.Name != "0004_events.sql" {
		t.Fatalf("unexpected migration lookup result: %+v, %v", item, ok)
	}
	if _, ok := findMigration(items, 99); ok {
		t.Fatal("unexpected migration for unknown version")
	}
}

func TestMediaFingerprintMigrationMovesTheUniqueIndex(t *testing.T) {
	items, err := embeddedMigrations()
	if err != nil {
		t.Fatalf("load embedded migrations: %v", err)
	}
	item, ok := findMigration(items, 8)
	if !ok {
		t.Fatal("expected media fingerprint migration")
	}
	for _, fragment := range []string{"ADD COLUMN fingerprint", "DROP INDEX idx_media_event_sha256", "idx_media_event_fingerprint"} {
		if !strings.Contains(item.SQL, fragment) {
			t.Fatalf("migration %s missing %q", item.Name, fragment)
		}
	}
}

func TestMediaFingerprintMigrationCreatesReplacementIndexBeforeDroppingForeignKeySupport(t *testing.T) {
	items, err := embeddedMigrations()
	if err != nil {
		t.Fatalf("load embedded migrations: %v", err)
	}
	item, ok := findMigration(items, 8)
	if !ok {
		t.Fatal("expected media fingerprint migration")
	}
	statements, err := splitMigrationStatements(item.SQL)
	if err != nil {
		t.Fatalf("split migration statements: %v", err)
	}
	addIndex := -1
	dropIndex := -1
	for index, statement := range statements {
		normalized := strings.ToUpper(statement)
		if strings.Contains(normalized, "ADD UNIQUE KEY IDX_MEDIA_EVENT_FINGERPRINT") {
			addIndex = index
		}
		if strings.Contains(normalized, "DROP INDEX IDX_MEDIA_EVENT_SHA256") {
			dropIndex = index
		}
	}
	if addIndex == -1 || dropIndex == -1 || addIndex >= dropIndex {
		t.Fatalf("replacement index must precede old index removal: add=%d drop=%d", addIndex, dropIndex)
	}
}

func TestReplacementEventIndexKeepsForeignKeyValidInMySQL(t *testing.T) {
	db := openMigrationTestDB(t)
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	parent := "migration_parent_" + suffix
	child := "migration_child_" + suffix
	if err := db.Exec("CREATE TABLE " + parent + " (id BIGINT UNSIGNED NOT NULL, PRIMARY KEY (id)) ENGINE=InnoDB").Error; err != nil {
		t.Fatalf("create parent table: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DROP TABLE IF EXISTS " + child).Error
		_ = db.Exec("DROP TABLE IF EXISTS " + parent).Error
	})
	if err := db.Exec("CREATE TABLE " + child + " (event_id BIGINT UNSIGNED NOT NULL, sha256 VARCHAR(128) NOT NULL, fingerprint VARCHAR(64) NOT NULL DEFAULT '', UNIQUE KEY idx_old (event_id, sha256), CONSTRAINT fk_event FOREIGN KEY (event_id) REFERENCES " + parent + " (id)) ENGINE=InnoDB").Error; err != nil {
		t.Fatalf("create child table: %v", err)
	}
	if err := executeMigrationStatement(db, "ALTER TABLE "+child+" ADD UNIQUE KEY idx_new (event_id, fingerprint)"); err != nil {
		t.Fatalf("create replacement index: %v", err)
	}
	if err := executeMigrationStatement(db, "ALTER TABLE "+child+" DROP INDEX idx_old"); err != nil {
		t.Fatalf("drop old foreign-key support index: %v", err)
	}
}

func TestSplitMigrationStatementsPreservesSemicolonsInsideQuotedStrings(t *testing.T) {
	got, err := splitMigrationStatements("UPDATE media SET processing_error = 'retry; later';\nALTER TABLE media ADD COLUMN fingerprint VARCHAR(64);")
	if err != nil {
		t.Fatalf("split migration statements: %v", err)
	}
	want := []string{
		"UPDATE media SET processing_error = 'retry; later'",
		"ALTER TABLE media ADD COLUMN fingerprint VARCHAR(64)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("statements=%q want=%q", got, want)
	}
}

func TestIsRecoverableMigrationStatementErrorOnlyAllowsPartialDDLRecovery(t *testing.T) {
	cases := []struct {
		name      string
		statement string
		err       error
		want      bool
	}{
		{name: "existing column", statement: "ALTER TABLE media ADD COLUMN fingerprint VARCHAR(64)", err: &goMySQL.MySQLError{Number: 1060}, want: true},
		{name: "existing index", statement: "ALTER TABLE media ADD UNIQUE KEY idx_media_event_fingerprint (event_id, fingerprint)", err: &goMySQL.MySQLError{Number: 1061}, want: true},
		{name: "existing nonunique index", statement: "ALTER TABLE media ADD KEY idx_media_purging_at (purging_at)", err: &goMySQL.MySQLError{Number: 1061}, want: true},
		{name: "missing old index", statement: "ALTER TABLE media DROP INDEX idx_media_event_sha256", err: &goMySQL.MySQLError{Number: 1091}, want: true},
		{name: "missing foreign key", statement: "ALTER TABLE media_upload_sessions DROP FOREIGN KEY fk_media_upload_sessions_event", err: &goMySQL.MySQLError{Number: 1091}, want: true},
		{name: "existing foreign key", statement: "ALTER TABLE media_upload_sessions ADD CONSTRAINT fk_media_upload_sessions_event FOREIGN KEY (event_id) REFERENCES events (id)", err: &goMySQL.MySQLError{Number: 1826}, want: true},
		{name: "unexpected update error", statement: "UPDATE media SET fingerprint = sha256", err: &goMySQL.MySQLError{Number: 1060}, want: false},
		{name: "unexpected database error", statement: "ALTER TABLE media ADD COLUMN fingerprint VARCHAR(64)", err: &goMySQL.MySQLError{Number: 1064}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRecoverableMigrationStatementError(tc.statement, tc.err); got != tc.want {
				t.Fatalf("recoverable=%v want=%v", got, tc.want)
			}
		})
	}
}

func TestExecuteMigrationStatementContinuesAfterRecoverableDDLError(t *testing.T) {
	db := openMigrationTestDB(t)
	table := fmt.Sprintf("migration_statement_%d", time.Now().UnixNano())
	if err := db.Exec("CREATE TABLE " + table + " (id BIGINT PRIMARY KEY, fingerprint VARCHAR(64) NOT NULL DEFAULT '')").Error; err != nil {
		t.Fatalf("create test table: %v", err)
	}
	t.Cleanup(func() { _ = db.Exec("DROP TABLE IF EXISTS " + table).Error })
	if err := db.Exec("INSERT INTO " + table + " (id) VALUES (1)").Error; err != nil {
		t.Fatalf("seed test table: %v", err)
	}

	if err := executeMigrationStatement(db, "ALTER TABLE "+table+" ADD COLUMN fingerprint VARCHAR(64)"); err != nil {
		t.Fatalf("ignore duplicate column: %v", err)
	}
	if err := executeMigrationStatement(db, "UPDATE "+table+" SET fingerprint = 'recovered' WHERE id = 1"); err != nil {
		t.Fatalf("run statement after duplicate column: %v", err)
	}
	var fingerprint string
	if err := db.Raw("SELECT fingerprint FROM " + table + " WHERE id = 1").Scan(&fingerprint).Error; err != nil {
		t.Fatalf("read recovered value: %v", err)
	}
	if fingerprint != "recovered" {
		t.Fatalf("fingerprint=%q want recovered", fingerprint)
	}
}

func TestAppliedMigrationChecksumUsesLedgerColumn(t *testing.T) {
	field, ok := reflect.TypeOf(appliedMigration{}).FieldByName("Sum")
	if !ok {
		t.Fatal("applied migration checksum field is missing")
	}
	if got := field.Tag.Get("gorm"); got != "column:checksum" {
		t.Fatalf("checksum gorm tag=%q want column:checksum", got)
	}
}

func TestMigrationLockSerializesConcurrentCallbacks(t *testing.T) {
	db := openMigrationTestDB(t)
	lockName := fmt.Sprintf("lifevault:test:migration:%d", time.Now().UnixNano())
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- withMigrationLock(context.Background(), db, lockName, 5, func(*gorm.DB) error {
			close(firstEntered)
			<-releaseFirst
			return nil
		})
	}()
	select {
	case <-firstEntered:
	case err := <-firstDone:
		t.Fatalf("first callback exited before acquiring lock: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("first callback did not acquire migration lock")
	}

	secondDone := make(chan error, 1)
	go func() {
		secondDone <- withMigrationLock(context.Background(), db, lockName, 5, func(*gorm.DB) error {
			return nil
		})
	}()
	select {
	case err := <-secondDone:
		t.Fatalf("second callback acquired migration lock before first released it: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	close(releaseFirst)
	if err := <-firstDone; err != nil {
		t.Fatalf("first callback returned error: %v", err)
	}
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("second callback returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second callback did not acquire migration lock after release")
	}
}

func openMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("TEST_DB_DRIVER") != "mysql" {
		t.Skip("set TEST_DB_DRIVER=mysql and TEST_DB_HOST/TEST_DB_PORT/TEST_DB_USER/TEST_DB_PASSWORD/TEST_DB_NAME to run migration lock integration test")
	}
	host := os.Getenv("TEST_DB_HOST")
	port := os.Getenv("TEST_DB_PORT")
	user := os.Getenv("TEST_DB_USER")
	password := os.Getenv("TEST_DB_PASSWORD")
	name := os.Getenv("TEST_DB_NAME")
	if host == "" || port == "" || user == "" || password == "" || name == "" {
		t.Skip("set TEST_DB_HOST/TEST_DB_PORT/TEST_DB_USER/TEST_DB_PASSWORD/TEST_DB_NAME to run migration lock integration test")
	}
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=UTC", user, password, host, port, name)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open migration test db: %v", err)
	}
	return db
}
