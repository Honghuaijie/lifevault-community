package migrations

import (
	"fmt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMySQL84MediaV2MigrationFreshUpgradeAndInterruptedLedger(t *testing.T) {
	admin := openMigrationTestDB(t)
	if user := os.Getenv("TEST_DB_MIGRATION_ADMIN_USER"); user != "" {
		var err error
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=true&loc=UTC", user, os.Getenv("TEST_DB_MIGRATION_ADMIN_PASSWORD"), os.Getenv("TEST_DB_HOST"), os.Getenv("TEST_DB_PORT"), os.Getenv("TEST_DB_NAME"))
		admin, err = gorm.Open(mysql.Open(dsn), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
	}
	var version string
	if err := admin.Raw("SELECT VERSION()").Scan(&version).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(version, "8.4.") {
		t.Fatalf("requires MySQL 8.4: %s", version)
	}
	for _, scenario := range []string{"fresh", "upgrade", "lost_ledger", "partial_schema"} {
		t.Run(scenario, func(t *testing.T) {
			name := fmt.Sprintf("test_cos_v2_%d", time.Now().UnixNano())
			if err := admin.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
				t.Fatal(err)
			}
			defer admin.Exec("DROP DATABASE " + name)
			err := admin.Connection(func(db *gorm.DB) error {
				var original string
				if err := db.Raw("SELECT DATABASE()").Scan(&original).Error; err != nil {
					return err
				}
				defer db.Exec("USE `" + strings.ReplaceAll(original, "`", "``") + "`")
				if err := db.Exec("USE " + name).Error; err != nil {
					return err
				}
				// Restore the pooled connection before handing it back to GORM.

				items, err := embeddedMigrations()
				if err != nil {
					return err
				}
				mediaV2Migration, ok := findMigration(items, 9)
				if !ok {
					return fmt.Errorf("media v2 migration is missing")
				}
				if scenario != "fresh" {
					if err := db.Exec("CREATE TABLE schema_migrations(version BIGINT UNSIGNED PRIMARY KEY,name VARCHAR(255) NOT NULL,checksum CHAR(64) NOT NULL,applied_at DATETIME(3) NOT NULL)").Error; err != nil {
						return err
					}
					for _, item := range items {
						if item.Version < 9 {
							if err := applyOne(db, item); err != nil {
								return err
							}
						}
					}
					if scenario == "lost_ledger" {
						if err := db.Exec(mediaV2Migration.SQL).Error; err != nil {
							return err
						}
					}
					if scenario == "partial_schema" {
						if err := db.Exec("ALTER TABLE media_processing_jobs ADD COLUMN lease_token VARCHAR(64) NOT NULL DEFAULT ''").Error; err != nil {
							return err
						}
					}
				}
				err = applyLocked(db)
				if scenario == "partial_schema" {
					if err == nil {
						return fmt.Errorf("partial DDL must not be registered as complete")
					}
					return nil
				}
				if err != nil {
					return err
				}
				if err := applyLocked(db); err != nil {
					return err
				}
				var nullable string
				if err := db.Raw("SELECT IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='media_processing_jobs' AND COLUMN_NAME='next_run_at'").Scan(&nullable).Error; err != nil {
					return err
				}
				if nullable != "YES" {
					return fmt.Errorf("next_run_at nullable=%s", nullable)
				}
				var count int64
				if err := db.Table("schema_migrations").Where("version=9").Count(&count).Error; err != nil {
					return err
				}
				if count != 1 {
					return fmt.Errorf("migration ledger count=%d", count)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
