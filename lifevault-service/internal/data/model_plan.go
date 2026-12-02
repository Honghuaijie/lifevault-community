package data

import "time"

type Plan struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement"`
	CreatedAt   time.Time `gorm:"not null;autoCreateTime"`
	UpdatedAt   time.Time `gorm:"not null;autoUpdateTime;index:idx_plans_owner_updated,priority:2"`
	OwnerID     uint64    `gorm:"not null;index:idx_plans_owner_updated,priority:1"`
	Name        string    `gorm:"size:100;not null"`
	Description string    `gorm:"size:500;not null;default:''"`
}

func (Plan) TableName() string {
	return "plans"
}
