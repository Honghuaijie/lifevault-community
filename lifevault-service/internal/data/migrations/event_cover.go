package migrations

import (
	"fmt"
	"gorm.io/gorm"
)

// 中断后可能已经存在同名列；确认真实结构后才记录迁移，避免误接纳损坏的 schema。
func verifyEventCoverSchema(db *gorm.DB) error {
	var column struct {
		Kind     string
		Nullable string
		Default  string
	}
	if err := db.Raw("SELECT COLUMN_TYPE AS kind,IS_NULLABLE AS nullable,COLUMN_DEFAULT AS `default` FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='events' AND COLUMN_NAME='cover_media_id'").Scan(&column).Error; err != nil {
		return err
	}
	if column.Kind != "bigint unsigned" || column.Nullable != "NO" || column.Default != "0" {
		return fmt.Errorf("event cover schema mismatch: %+v", column)
	}
	return nil
}
