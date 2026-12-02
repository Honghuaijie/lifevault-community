package migrations

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	goMySQL "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// SQL files are append-only. A migration is never edited after it has been
// applied; add a new, higher-numbered file for every schema change.
//
//go:embed *.sql
var migrationFiles embed.FS

const migrationTable = "schema_migrations"

const (
	migrationLockName          = "lifevault:schema_migrations"
	migrationLockTimeoutSecond = 60
)

var knownTables = []string{
	"accounts",
	"auth_sessions",
	"plans",
	"events",
	"media_upload_sessions",
	"media",
	"media_processing_jobs",
}

type migration struct {
	Version uint64
	Name    string
	SQL     string
	Sum     string
}

type appliedMigration struct {
	Version uint64
	Name    string
	Sum     string `gorm:"column:checksum"`
}

// Apply creates the migration ledger and applies every pending SQL migration.
// Existing databases are accepted only when they already contain the complete
// known schema; this safely baselines databases previously managed by GORM
// AutoMigrate without silently accepting a partial or damaged schema.
func Apply(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return errors.New("migration database is nil")
	}
	return withMigrationLock(ctx, db, migrationLockName, migrationLockTimeoutSecond, applyLocked)
}

// withMigrationLock holds a MySQL named lock on one pinned connection while
// fn runs. The connection pinning is required because named locks belong to a
// single MySQL connection and must not be released through another pooled
// connection.
func withMigrationLock(ctx context.Context, db *gorm.DB, lockName string, timeoutSeconds int, fn func(*gorm.DB) error) (err error) {
	if db == nil {
		return errors.New("migration database is nil")
	}
	if strings.TrimSpace(lockName) == "" {
		return errors.New("migration lock name is empty")
	}
	if timeoutSeconds < 0 {
		return errors.New("migration lock timeout must not be negative")
	}
	if fn == nil {
		return errors.New("migration lock callback is nil")
	}

	return db.WithContext(ctx).Connection(func(conn *gorm.DB) (err error) {
		var acquired int64
		if err := conn.Raw("SELECT GET_LOCK(?, ?)", lockName, timeoutSeconds).Scan(&acquired).Error; err != nil {
			return fmt.Errorf("acquire migration lock: %w", err)
		}
		if acquired != 1 {
			return fmt.Errorf("acquire migration lock: GET_LOCK returned %d", acquired)
		}
		defer func() {
			var released int64
			releaseErr := conn.Raw("SELECT RELEASE_LOCK(?)", lockName).Scan(&released).Error
			if releaseErr != nil {
				if err == nil {
					err = fmt.Errorf("release migration lock: %w", releaseErr)
				}
				return
			}
			if released != 1 && err == nil {
				err = fmt.Errorf("release migration lock: RELEASE_LOCK returned %d", released)
			}
		}()
		return fn(conn)
	})
}

func applyLocked(db *gorm.DB) error {
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
  version BIGINT UNSIGNED NOT NULL,
  name VARCHAR(255) NOT NULL,
  checksum CHAR(64) NOT NULL,
  applied_at DATETIME(3) NOT NULL,
  PRIMARY KEY (version),
  UNIQUE KEY idx_schema_migrations_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`).Error; err != nil {
		return fmt.Errorf("create migration ledger: %w", err)
	}

	items, err := embeddedMigrations()
	if err != nil {
		return err
	}
	applied, err := loadApplied(db)
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		count, err := countKnownTables(db)
		if err != nil {
			return err
		}
		if count != 0 && count != len(knownTables) {
			return fmt.Errorf("refuse migration baseline: found %d of %d known tables", count, len(knownTables))
		}
	}

	for _, row := range applied {
		item, ok := findMigration(items, row.Version)
		if !ok {
			return fmt.Errorf("applied migration %d (%s) is missing from the binary", row.Version, row.Name)
		}
		if row.Name != item.Name || row.Sum != item.Sum {
			return fmt.Errorf("migration %d checksum mismatch: database=%s binary=%s", row.Version, row.Sum, item.Sum)
		}
	}

	for _, item := range items {
		if _, ok := applied[item.Version]; ok {
			continue
		}
		if err := applyOne(db, item); err != nil {
			return err
		}
	}
	count, err := countKnownTables(db)
	if err != nil {
		return err
	}
	if count != len(knownTables) {
		return fmt.Errorf("migration completed with incomplete schema: found %d of %d known tables", count, len(knownTables))
	}
	return nil
}

func embeddedMigrations() ([]migration, error) {
	var items []migration
	err := fs.WalkDir(migrationFiles, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".sql" {
			return nil
		}
		name := filepath.Base(path)
		parts := strings.SplitN(name, "_", 2)
		if len(parts) != 2 {
			return fmt.Errorf("migration filename %q must start with <version>_", name)
		}
		version, err := strconv.ParseUint(parts[0], 10, 64)
		if err != nil || version == 0 {
			return fmt.Errorf("migration filename %q has invalid version", name)
		}
		contents, err := fs.ReadFile(migrationFiles, path)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		sql := strings.TrimSpace(string(contents))
		if sql == "" {
			return fmt.Errorf("migration %s is empty", name)
		}
		sum := sha256.Sum256([]byte(sql))
		items = append(items, migration{Version: version, Name: name, SQL: sql, Sum: hex.EncodeToString(sum[:])})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Version < items[j].Version })
	for i := 1; i < len(items); i++ {
		if items[i-1].Version == items[i].Version {
			return nil, fmt.Errorf("duplicate migration version %d", items[i].Version)
		}
	}
	return items, nil
}

func loadApplied(db *gorm.DB) (map[uint64]appliedMigration, error) {
	rows := make([]appliedMigration, 0)
	if err := db.Table(migrationTable).Select("version, name, checksum").Order("version ASC").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("load applied migrations: %w", err)
	}
	result := make(map[uint64]appliedMigration, len(rows))
	for _, row := range rows {
		result[row.Version] = row
	}
	return result, nil
}

func applyOne(db *gorm.DB, item migration) error {
	statements, err := splitMigrationStatements(item.SQL)
	if err != nil {
		return fmt.Errorf("parse migration %d (%s): %w", item.Version, item.Name, err)
	}
	for index, statement := range statements {
		if err := executeMigrationStatement(db, statement); err != nil {
			return fmt.Errorf("apply migration %d (%s) statement %d: %w", item.Version, item.Name, index+1, err)
		}
	}
	if item.Name == "0009_media_processing_v2.sql" {
		if err := verifyMediaV2Schema(db); err != nil {
			return err
		}
	}
	if item.Name == "0013_event_cover.sql" {
		if err := verifyEventCoverSchema(db); err != nil {
			return err
		}
	}
	if err := db.Exec("INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP(3))", item.Version, item.Name, item.Sum).Error; err != nil {
		return fmt.Errorf("record migration %d (%s): %w", item.Version, item.Name, err)
	}
	return nil
}

func executeMigrationStatement(db *gorm.DB, statement string) error {
	err := db.Session(&gorm.Session{NewDB: true}).Exec(statement).Error
	if err != nil && !isRecoverableMigrationStatementError(statement, err) {
		return err
	}
	return nil
}

func isRecoverableMigrationStatementError(statement string, err error) bool {
	var mysqlErr *goMySQL.MySQLError
	if !errors.As(err, &mysqlErr) {
		return false
	}
	normalized := " " + strings.ToUpper(strings.Join(strings.Fields(statement), " ")) + " "
	switch {
	case strings.Contains(normalized, " ADD COLUMN "):
		return mysqlErr.Number == 1060 // Duplicate column name.
	case strings.Contains(normalized, " ADD UNIQUE KEY "):
		return mysqlErr.Number == 1061 // Duplicate key name.
	case strings.Contains(normalized, " ADD KEY ") || strings.Contains(normalized, " ADD INDEX "):
		return mysqlErr.Number == 1061 // Duplicate key name after a partial DDL run.
	case strings.Contains(normalized, " DROP INDEX "):
		return mysqlErr.Number == 1091 // Can't DROP; check that column/key exists.
	case strings.Contains(normalized, " DROP FOREIGN KEY "):
		return mysqlErr.Number == 1091 // A previous partial run already removed the foreign key.
	case strings.Contains(normalized, " ADD CONSTRAINT ") && strings.Contains(normalized, " FOREIGN KEY "):
		return mysqlErr.Number == 1826 // Duplicate foreign-key name after a partial run.
	default:
		return false
	}
}

func splitMigrationStatements(sql string) ([]string, error) {
	statements := make([]string, 0, 1)
	start := 0
	var quote byte
	inLineComment := false
	inBlockComment := false
	for index := 0; index < len(sql); index++ {
		current := sql[index]
		if inLineComment {
			if current == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			if current == '*' && index+1 < len(sql) && sql[index+1] == '/' {
				inBlockComment = false
				index++
			}
			continue
		}
		if quote != 0 {
			if current == '\\' {
				index++
				continue
			}
			if current == quote {
				if index+1 < len(sql) && sql[index+1] == quote {
					index++
					continue
				}
				quote = 0
			}
			continue
		}
		switch current {
		case '\'', '"', '`':
			quote = current
		case '#':
			inLineComment = true
		case '-':
			if index+2 < len(sql) && sql[index+1] == '-' && (sql[index+2] == ' ' || sql[index+2] == '\t') {
				inLineComment = true
				index++
			}
		case '/':
			if index+1 < len(sql) && sql[index+1] == '*' {
				inBlockComment = true
				index++
			}
		case ';':
			if statement := strings.TrimSpace(sql[start:index]); statement != "" {
				statements = append(statements, statement)
			}
			start = index + 1
		}
	}
	if quote != 0 || inBlockComment {
		return nil, errors.New("unterminated quoted string or block comment")
	}
	if statement := strings.TrimSpace(sql[start:]); statement != "" {
		statements = append(statements, statement)
	}
	if len(statements) == 0 {
		return nil, errors.New("migration contains no executable statements")
	}
	return statements, nil
}

func countKnownTables(db *gorm.DB) (int, error) {
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name IN ?", knownTables).Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("inspect existing schema: %w", err)
	}
	return int(count), nil
}

func findMigration(items []migration, version uint64) (migration, bool) {
	for _, item := range items {
		if item.Version == version {
			return item, true
		}
	}
	return migration{}, false
}
