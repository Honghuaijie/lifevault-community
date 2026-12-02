package biz

import (
	"context"
	"time"
)

const MediaJobTypeProcessV2 = "media_process_v2"
const MediaJobStatusRetryWait = "retry_wait"

type MediaLease struct {
	MediaProcessingJob
	LeaseToken      string
	LeaseExpiresAt  *time.Time
	ResultKey       string
	ResultETag      string
	ResultSizeBytes int64
}

// MediaLeaseRepo keeps media and queue transitions in the same transaction.
type MediaLeaseRepo interface {
	GetMediaLease(context.Context, int32, int32) (*MediaLease, error)
	AcquireMediaLease(context.Context, int32, string, time.Duration) (*MediaLease, error)
	RecoverMediaLeases(context.Context, int32) error
	RenewMediaLease(context.Context, int32, int32, string, time.Duration) error
	SetMediaLeaseResult(context.Context, int32, int32, string, string) error
	CompleteMediaLease(context.Context, int32, int32, string, string, int64) error
	FailMediaLease(context.Context, int32, int32, string, string, bool) error
	ListMediaLeaseOwners(context.Context) ([]int32, error)
	HasActiveMediaLease(context.Context, int32, int32) (bool, error)
	ResumePausedForRestore(context.Context, int32, int32, time.Time) error
}
