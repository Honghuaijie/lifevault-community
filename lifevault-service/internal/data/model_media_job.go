package data

import "time"

type MediaProcessingJob struct {
	ID              uint64     `gorm:"primaryKey;autoIncrement"`
	CreatedAt       time.Time  `gorm:"not null;autoCreateTime"`
	UpdatedAt       time.Time  `gorm:"not null;autoUpdateTime"`
	MediaID         uint64     `gorm:"not null;uniqueIndex:idx_media_processing_jobs_media_job_type,priority:1;index:idx_media_processing_jobs_status_next_run,priority:2"`
	Media           Media      `gorm:"foreignKey:MediaID;references:ID;constraint:OnUpdate:RESTRICT,OnDelete:CASCADE;"`
	JobType         string     `gorm:"size:64;not null;uniqueIndex:idx_media_processing_jobs_media_job_type,priority:2"`
	Status          string     `gorm:"size:32;not null;index:idx_media_processing_jobs_status_next_run,priority:1"`
	Attempts        int32      `gorm:"not null;default:0"`
	MaxAttempts     int32      `gorm:"not null;default:3"`
	NextRunAt       *time.Time `gorm:"index:idx_media_processing_jobs_status_next_run,priority:3"`
	LockedAt        *time.Time `gorm:"index:idx_media_processing_jobs_locked_at"`
	LockedBy        string     `gorm:"size:128;not null;default:''"`
	LeaseToken      string     `gorm:"size:64;not null;default:''"`
	LeaseExpiresAt  *time.Time
	ResultKey       string `gorm:"size:1024;not null;default:''"`
	ResultETag      string `gorm:"column:result_etag;size:255;not null;default:''"`
	ResultSizeBytes int64  `gorm:"not null;default:0"`
	LastError       string `gorm:"type:text"`
}

func (MediaProcessingJob) TableName() string {
	return "media_processing_jobs"
}
