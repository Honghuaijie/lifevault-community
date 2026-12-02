package data

import "time"

type MediaUploadSession struct {
	ID           string    `gorm:"primaryKey;size:64"`
	CreatedAt    time.Time `gorm:"not null;autoCreateTime"`
	UpdatedAt    time.Time `gorm:"not null;autoUpdateTime"`
	OwnerID      uint64    `gorm:"not null;index:idx_media_upload_sessions_owner_event_status_expires,priority:1"`
	EventID      *uint64   `gorm:"index:idx_media_upload_sessions_owner_event_status_expires,priority:2"`
	Event        Event     `gorm:"foreignKey:EventID;references:ID;constraint:OnUpdate:RESTRICT,OnDelete:RESTRICT;"`
	ObjectKey    string    `gorm:"size:512;not null"`
	OriginalName string    `gorm:"size:255;not null"`
	MimeType     string    `gorm:"size:127;not null"`
	MediaType    string    `gorm:"size:32;not null"`
	SizeBytes    int64     `gorm:"not null"`
	SHA256       string    `gorm:"size:128;not null"`
	Fingerprint  string    `gorm:"size:64;not null"`
	Status       string    `gorm:"size:32;not null;index:idx_media_upload_sessions_owner_event_status_expires,priority:3"`
	ExpiresAt    time.Time `gorm:"not null;index:idx_media_upload_sessions_owner_event_status_expires,priority:4"`
	ConfirmedAt  *time.Time
}

func (MediaUploadSession) TableName() string {
	return "media_upload_sessions"
}
