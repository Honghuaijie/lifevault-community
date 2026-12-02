package data

import (
	"time"

	"gorm.io/gorm"
)

type Event struct {
	// 保留失效的偏好 ID 供媒体恢复后重新生效；不设外键，媒体永久清理后自动回退。
	CoverMediaID uint64         `gorm:"not null;default:0"`
	ID           uint64         `gorm:"primaryKey;autoIncrement"`
	CreatedAt    time.Time      `gorm:"not null;autoCreateTime"`
	UpdatedAt    time.Time      `gorm:"not null;autoUpdateTime"`
	DeletedAt    gorm.DeletedAt `gorm:"index;index:idx_events_owner_deleted,priority:2"`
	OwnerID      uint64         `gorm:"not null;index:idx_events_owner_plan_date,priority:1;index:idx_events_owner_deleted,priority:1"`
	PlanID       uint64         `gorm:"not null;index:idx_events_owner_plan_date,priority:2"`
	Plan         Plan           `gorm:"foreignKey:PlanID;references:ID;constraint:OnUpdate:RESTRICT,OnDelete:RESTRICT;"`
	Name         string         `gorm:"size:100;not null"`
	EventDate    time.Time      `gorm:"type:date;not null;index:idx_events_owner_plan_date,priority:3"`
	Location     string         `gorm:"size:200;not null;default:''"`
	NoteJSON     []byte         `gorm:"type:json"`
}

func (Event) TableName() string {
	return "events"
}
