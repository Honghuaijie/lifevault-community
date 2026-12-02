package data

import "time"

type Account struct {
	ID                uint64    `gorm:"primaryKey;autoIncrement"`
	CreatedAt         time.Time `gorm:"not null;autoCreateTime"`
	UpdatedAt         time.Time `gorm:"not null;autoUpdateTime"`
	Username          string    `gorm:"size:64;not null;uniqueIndex"`
	PasswordHash      string    `gorm:"size:255;not null"`
	Status            int32     `gorm:"not null;default:1;index"`
	TokenVersion      uint64    `gorm:"not null;default:1"`
	PasswordChangedAt time.Time `gorm:"not null"`
}

func (Account) TableName() string {
	return "accounts"
}

type AuthSession struct {
	ID           uint64     `gorm:"primaryKey;autoIncrement"`
	SessionKey   string     `gorm:"size:36;not null;index:idx_auth_sessions_session_key"`
	CreatedAt    time.Time  `gorm:"not null;autoCreateTime"`
	UpdatedAt    time.Time  `gorm:"not null;autoUpdateTime"`
	AccountID    uint64     `gorm:"not null;index"`
	TokenVersion uint64     `gorm:"not null;default:1"`
	TokenHash    string     `gorm:"size:64;not null;uniqueIndex"`
	UserAgent    string     `gorm:"size:512;not null;default:''"`
	ExpiresAt    time.Time  `gorm:"not null;index"`
	RevokedAt    *time.Time `gorm:"index"`
}

func (AuthSession) TableName() string {
	return "auth_sessions"
}
