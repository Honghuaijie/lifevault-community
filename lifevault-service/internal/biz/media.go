package biz

import (
	"context"
	"time"
)

const (
	MediaTypeImage = "image"
	MediaTypeVideo = "video"

	MediaUploadSessionStatusIssued    = "issued"
	MediaUploadSessionStatusConfirmed = "confirmed"
	MediaUploadSessionStatusExpired   = "expired"
	MediaUploadSessionStatusCancelled = "cancelled"

	MediaUploadStatusPending   = "pending"
	MediaUploadStatusConfirmed = "confirmed"

	MediaProcessingStatusPending    = "pending"
	MediaProcessingStatusProcessing = "processing"
	MediaProcessingStatusReady      = "ready"
	MediaProcessingStatusFailed     = "failed"

	MediaJobTypeImageThumbnail = "image_thumbnail"
	MediaJobTypeImagePreview   = "image_preview"
	MediaJobTypeVideoPreview   = "video_preview"
	MediaJobTypeVideoCover     = "video_cover"

	MediaJobStatusPending       = "pending"
	MediaJobStatusRunning       = "running"
	MediaJobStatusSuccess       = "success"
	MediaJobStatusFailed        = "failed"
	MediaJobStatusPausedDeleted = "paused_deleted"
	MediaJobStatusCancelled     = "cancelled"
)

type MediaUploadSession struct {
	ID           string
	OwnerID      int32
	EventID      int32
	ObjectKey    string
	OriginalName string
	MimeType     string
	MediaType    string
	SizeBytes    int64
	SHA256       string
	Fingerprint  string
	Status       string
	ExpiresAt    time.Time
	ConfirmedAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Media struct {
	ID               int32
	OwnerID          int32
	EventID          int32
	OriginalName     string
	Extension        string
	MimeType         string
	MediaType        string
	SizeBytes        int64
	SHA256           string
	Fingerprint      string
	OriginalKey      string
	PreviewKey       string
	ThumbnailKey     string
	CoverKey         string
	UploadStatus     string
	ProcessingStatus string
	ProcessingError  string
	ProcessedAt      *time.Time
	DeletedAt        *time.Time
	PurgeAt          *time.Time
	PurgingAt        *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type MediaProcessingJob struct {
	ID          int32
	MediaID     int32
	JobType     string
	Status      string
	Attempts    int32
	MaxAttempts int32
	NextRunAt   time.Time
	LockedAt    *time.Time
	LockedBy    string
	LastError   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type MediaUploadSessionRepo interface {
	Create(context.Context, *MediaUploadSession) (*MediaUploadSession, error)
	GetByID(context.Context, int32, string) (*MediaUploadSession, error)
	ConfirmIssued(context.Context, int32, string, time.Time) (*MediaUploadSession, error)
}

type MediaRepo interface {
	Create(context.Context, *Media) (*Media, error)
	GetByID(context.Context, int32, int32) (*Media, error)
	GetDeletedByID(context.Context, int32, int32) (*Media, error)
	ListByEvent(context.Context, int32, int32, bool) ([]*Media, error)
	FindByEventFingerprint(context.Context, int32, int32, string) (*Media, error)
	UpdateProcessing(context.Context, int32, int32, *MediaProcessingPatch) (*Media, error)
	SoftDelete(context.Context, int32, int32, time.Time, time.Time) (*Media, error)
	SoftDeleteBatch(context.Context, int32, []int32, time.Time, time.Time) ([]*Media, error)
	Restore(context.Context, int32, int32) (*Media, error)
	ClaimForPurge(context.Context, int32, int32) (*Media, error)
	PermanentlyDelete(context.Context, int32, int32) error
	ListPurgeDue(context.Context, int32, time.Time, int) ([]*Media, error)
	// ListOwnersWithPurgeDue 保留旧的按账号回收查询；普通媒体 API 不应绕过 owner 作用域。
	ListOwnersWithPurgeDue(context.Context, time.Time, int) ([]int32, error)
	CountByEvent(context.Context, int32, int32, bool) (int64, error)
	CountDeletedByEvent(context.Context, int32, int32) (int64, error)
}

type MediaProcessingPatch struct {
	ProcessingStatus string
	ProcessingError  *string
	ProcessedAt      *time.Time
	PreviewKey       *string
	ThumbnailKey     *string
	CoverKey         *string
}

type MediaJobRepo interface {
	CreateIfAbsent(context.Context, int32, *MediaProcessingJob) (*MediaProcessingJob, error)
	ResetFailedForRetry(context.Context, int32, int32, string, time.Time) (*MediaProcessingJob, error)
	ListByMediaID(context.Context, int32, int32) ([]*MediaProcessingJob, error)
	AcquireNextRunnable(context.Context, int32, time.Time, time.Duration, string) (*MediaProcessingJob, error)
	// ListOwnersWithRunnableJobs 是媒体 Worker 唯一允许的全局枚举入口；普通媒体 API 不应绕过 owner 作用域。
	ListOwnersWithRunnableJobs(context.Context, time.Time, time.Duration, int) ([]int32, error)
	MarkSucceeded(context.Context, int32, int32, string, time.Time) (*MediaProcessingJob, error)
	MarkFailed(context.Context, int32, int32, string, string, time.Time, *time.Time) (*MediaProcessingJob, error)
}
