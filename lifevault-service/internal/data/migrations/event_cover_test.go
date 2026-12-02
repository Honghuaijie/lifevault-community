package migrations

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	goMySQL "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestEventCoverMigrationIsAppendOnly(t *testing.T) {
	items, err := embeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	item, ok := findMigration(items, 13)
	if !ok {
		t.Fatal("manual event cover migration 0013 is missing")
	}
	if item.Name != "0013_event_cover.sql" || !strings.Contains(item.SQL, "cover_media_id BIGINT UNSIGNED NOT NULL DEFAULT 0") {
		t.Fatalf("wrong cover preference schema: %+v", item)
	}
}

func TestEventCoverMigrationUpgradeAndRecovery(t *testing.T) {
	admin := openMigrationAdminTestDB(t)
	for _, scenario := range []string{"fresh", "upgrade", "interrupted", "malformed"} {
		t.Run(scenario, func(t *testing.T) {
			name := fmt.Sprintf("test_event_cover_%d", time.Now().UnixNano())
			if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := admin.Exec("DROP DATABASE " + name).Error; err != nil {
					t.Errorf("drop isolated migration database: %v", err)
				}
			})
			err := admin.Connection(func(db *gorm.DB) error {
				var original string
				if err := db.Raw("SELECT DATABASE()").Scan(&original).Error; err != nil {
					return err
				}
				defer func() {
					if err := db.Exec("USE `" + strings.ReplaceAll(original, "`", "``") + "`").Error; err != nil {
						t.Errorf("restore migration connection database: %v", err)
					}
				}()
				if err := db.Exec("USE " + name).Error; err != nil {
					return err
				}
				items, err := embeddedMigrations()
				if err != nil {
					return err
				}
				cover, ok := findMigration(items, 13)
				if !ok {
					return fmt.Errorf("migration 13 missing")
				}
				if scenario != "fresh" {
					if err := db.Exec("CREATE TABLE schema_migrations(version BIGINT UNSIGNED PRIMARY KEY,name VARCHAR(255) NOT NULL,checksum CHAR(64) NOT NULL,applied_at DATETIME(3) NOT NULL)").Error; err != nil {
						return err
					}
					for _, item := range items {
						if item.Version < 13 {
							if err := applyOne(db, item); err != nil {
								return err
							}
						}
					}
					if err := db.Exec("INSERT INTO accounts (id,username,password_hash,created_at,updated_at,password_changed_at) VALUES (7,'cover-owner','hash',NOW(3),NOW(3),NOW(3))").Error; err != nil {
						return err
					}
					if err := db.Exec("INSERT INTO plans (id,owner_id,name,created_at,updated_at) VALUES (1,7,'plan',NOW(3),NOW(3))").Error; err != nil {
						return err
					}
					if err := db.Exec("INSERT INTO events (id,owner_id,plan_id,name,event_date,created_at,updated_at) VALUES (1,7,1,'retained','2026-10-28',NOW(3),NOW(3))").Error; err != nil {
						return err
					}
					if scenario == "interrupted" {
						if err := db.Exec(cover.SQL).Error; err != nil {
							return err
						}
					}
				}
				if scenario == "malformed" {
					if err := db.Exec("ALTER TABLE events ADD COLUMN cover_media_id INT NULL").Error; err != nil {
						return err
					}
					if err := applyLocked(db); err == nil {
						return fmt.Errorf("malformed column incorrectly registered as applied")
					}
					var count int64
					if err := db.Raw("SELECT COUNT(*) FROM schema_migrations WHERE version=13").Scan(&count).Error; err != nil {
						return err
					}
					if count != 0 {
						return fmt.Errorf("malformed schema recorded in ledger")
					}
					return nil
				}
				if err := applyLocked(db); err != nil {
					return err
				}
				if err := applyLocked(db); err != nil {
					return err
				}
				var col struct {
					ColumnType    string
					IsNullable    string
					ColumnDefault string
				}
				if err := db.Raw("SELECT COLUMN_TYPE AS column_type,IS_NULLABLE AS is_nullable,COLUMN_DEFAULT AS column_default FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='events' AND COLUMN_NAME='cover_media_id'").Scan(&col).Error; err != nil {
					return err
				}
				if col.ColumnType != "bigint unsigned" || col.IsNullable != "NO" || col.ColumnDefault != "0" {
					return fmt.Errorf("incorrect column: %+v", col)
				}
				if scenario != "fresh" {
					var row struct {
						Name         string
						CoverMediaID uint64
					}
					if err := db.Raw("SELECT name, cover_media_id FROM events WHERE id=1").Scan(&row).Error; err != nil {
						return err
					}
					if row.Name != "retained" || row.CoverMediaID != 0 {
						return fmt.Errorf("upgrade lost existing event: %+v", row)
					}
				}
				var count int64
				if err := db.Raw("SELECT COUNT(*) FROM schema_migrations WHERE version=13").Scan(&count).Error; err != nil {
					return err
				}
				if count != 1 {
					return fmt.Errorf("wrong migration ledger count: %d", count)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// 独立建库的测试显式使用管理员凭证，普通应用用户仅访问自身测试库。
func openMigrationAdminTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	user := os.Getenv("TEST_DB_MIGRATION_ADMIN_USER")
	password := os.Getenv("TEST_DB_MIGRATION_ADMIN_PASSWORD")
	host := os.Getenv("TEST_DB_HOST")
	port := os.Getenv("TEST_DB_PORT")
	name := os.Getenv("TEST_DB_NAME")
	if os.Getenv("TEST_DB_DRIVER") != "mysql" || host == "" || port == "" || name == "" || user == "" || password == "" {
		t.Skip("MySQL migration admin credentials and TEST_DB_HOST/TEST_DB_PORT/TEST_DB_NAME required for isolated migration test")
	}
	config := goMySQL.NewConfig()
	config.User, config.Passwd, config.Net = user, password, "tcp"
	config.Addr = host + ":" + port
	config.DBName, config.ParseTime, config.Loc = name, true, time.UTC
	config.Params = map[string]string{"charset": "utf8mb4"}
	db, err := gorm.Open(mysql.Open(config.FormatDSN()), &gorm.Config{})
	if err != nil {
		t.Fatalf("open migration admin test db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get migration admin test pool: %v", err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("close migration admin test pool: %v", err)
		}
	})
	return db
}
