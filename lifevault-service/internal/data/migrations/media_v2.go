package migrations

import (
	"fmt"
	"gorm.io/gorm"
)

// A duplicate-column response alone cannot prove a multi-action ALTER finished.
// Verify the postcondition before recording the migration, including recovery
// from an acknowledged DDL whose ledger INSERT failed.
func verifyMediaV2Schema(db *gorm.DB) error {
	type column struct {
		Name     string
		Kind     string
		Nullable string
		Default  *string
	}
	var columns []column
	if err := db.Raw("SELECT COLUMN_NAME AS name,COLUMN_TYPE AS kind,IS_NULLABLE AS nullable,COLUMN_DEFAULT AS `default` FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='media_processing_jobs'").Scan(&columns).Error; err != nil {
		return err
	}
	expected := map[string]string{"next_run_at": "datetime(3)", "lease_token": "varchar(64)", "lease_expires_at": "datetime(3)", "result_key": "varchar(1024)", "result_etag": "varchar(255)", "result_size_bytes": "bigint"}
	for _, c := range columns {
		kind, ok := expected[c.Name]
		if !ok {
			continue
		}
		nullable := "NO"
		if c.Name == "next_run_at" || c.Name == "lease_expires_at" {
			nullable = "YES"
		}
		if c.Kind != kind || c.Nullable != nullable {
			return fmt.Errorf("media v2 migration column %s differs from required schema; manual review required", c.Name)
		}
		if nullable == "YES" {
			if c.Default != nil {
				return fmt.Errorf("media v2 time default must be NULL")
			}
		} else {
			want := ""
			if c.Name == "result_size_bytes" {
				want = "0"
			}
			if c.Default == nil || *c.Default != want {
				return fmt.Errorf("media v2 column default mismatch: %s", c.Name)
			}
		}
		delete(expected, c.Name)
	}
	if len(expected) != 0 {
		return fmt.Errorf("media v2 migration is incomplete: missing columns")
	}
	for name, want := range map[string]string{"idx_media_jobs_v2_schedule": "job_type,status,next_run_at,id", "idx_media_jobs_v2_lease": "job_type,status,lease_expires_at,id"} {
		var columns string
		if err := db.Raw("SELECT COALESCE(GROUP_CONCAT(COLUMN_NAME ORDER BY SEQ_IN_INDEX SEPARATOR ','),'') FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='media_processing_jobs' AND INDEX_NAME=?", name).Scan(&columns).Error; err != nil {
			return err
		}
		if columns != want {
			return fmt.Errorf("media v2 index missing or incorrect: %s", name)
		}
	}
	return nil
}
