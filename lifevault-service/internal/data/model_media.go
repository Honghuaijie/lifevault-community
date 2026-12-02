package data

import "time"

type Media struct {
	ID               uint64    `gorm:"primaryKey;autoIncrement"`
	CreatedAt        time.Time `gorm:"not null;autoCreateTime"`
	UpdatedAt        time.Time `gorm:"not null;autoUpdateTime;index:idx_media_owner_updated,priority:2"`
	OwnerID          uint64    `gorm:"not null;index:idx_media_owner_updated,priority:1;index:idx_media_owner_event,priority:1;index:idx_media_owner_deleted,priority:1;index:idx_media_owner_processing_purge,priority:1"`
	EventID          uint64    `gorm:"not null;index:idx_media_owner_event,priority:2;uniqueIndex:idx_media_event_fingerprint,priority:1"`
	Event            Event     `gorm:"foreignKey:EventID;references:ID;constraint:OnUpdate:RESTRICT,OnDelete:RESTRICT;"`
	OriginalName     string    `gorm:"size:255;not null"`
	Extension        string    `gorm:"size:32;not null;default:''"`
	MimeType         string    `gorm:"size:127;not null"`
	MediaType        string    `gorm:"size:32;not null"`
	SizeBytes        int64     `gorm:"not null"`
	SHA256           string    `gorm:"size:128;not null"`
	Fingerprint      string    `gorm:"size:64;not null;uniqueIndex:idx_media_event_fingerprint,priority:2"`
	OriginalKey      string    `gorm:"size:512;not null"`
	PreviewKey       string    `gorm:"size:512;not null;default:''"`
	ThumbnailKey     string    `gorm:"size:512;not null;default:''"`
	CoverKey         string    `gorm:"size:512;not null;default:''"`
	UploadStatus     string    `gorm:"size:32;not null"`
	ProcessingStatus string    `gorm:"size:32;not null;index:idx_media_processing_status;index:idx_media_owner_processing_purge,priority:2"`
	ProcessingError  string    `gorm:"type:text"`
	ProcessedAt      *time.Time
	DeletedAt        *time.Time `gorm:"index:idx_media_owner_deleted,priority:2"`
	PurgeAt          *time.Time `gorm:"index:idx_media_purge_at;index:idx_media_owner_processing_purge,priority:3"`
	PurgingAt        *time.Time `gorm:"index:idx_media_purging_at"`
}

func (Media) TableName() string {
	return "media"
}
