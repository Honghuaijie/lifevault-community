package worker

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/processor"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
)

type workerJobRepoFake struct {
	owner int32
	job   *biz.MediaProcessingJob
}

func (f *workerJobRepoFake) CreateIfAbsent(context.Context, int32, *biz.MediaProcessingJob) (*biz.MediaProcessingJob, error) {
	return f.job, nil
}
func (f *workerJobRepoFake) ResetFailedForRetry(context.Context, int32, int32, string, time.Time) (*biz.MediaProcessingJob, error) {
	return nil, nil
}
func (f *workerJobRepoFake) ListByMediaID(context.Context, int32, int32) ([]*biz.MediaProcessingJob, error) {
	if f.job == nil {
		return nil, nil
	}
	return []*biz.MediaProcessingJob{f.job}, nil
}
func (f *workerJobRepoFake) AcquireNextRunnable(context.Context, int32, time.Time, time.Duration, string) (*biz.MediaProcessingJob, error) {
	if f.job == nil {
		return nil, nil
	}
	f.job.Status = biz.MediaJobStatusRunning
	f.job.LockedBy = "worker-1"
	return f.job, nil
}
func (f *workerJobRepoFake) ListOwnersWithRunnableJobs(context.Context, time.Time, time.Duration, int) ([]int32, error) {
	return []int32{f.owner}, nil
}
func (f *workerJobRepoFake) MarkSucceeded(context.Context, int32, int32, string, time.Time) (*biz.MediaProcessingJob, error) {
	f.job.Status = biz.MediaJobStatusSuccess
	return f.job, nil
}
func (f *workerJobRepoFake) MarkFailed(_ context.Context, _ int32, _ int32, _ string, message string, _ time.Time, next *time.Time) (*biz.MediaProcessingJob, error) {
	f.job.Attempts++
	f.job.LastError = message
	f.job.LockedBy = ""
	f.job.LockedAt = nil
	if next == nil {
		f.job.Status = biz.MediaJobStatusFailed
	} else {
		f.job.Status = biz.MediaJobStatusPending
		f.job.NextRunAt = *next
	}
	return f.job, nil
}

type workerMediaRepoFake struct{ media *biz.Media }

func (f *workerMediaRepoFake) Create(context.Context, *biz.Media) (*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) GetByID(context.Context, int32, int32) (*biz.Media, error) {
	return f.media, nil
}
func (f *workerMediaRepoFake) GetDeletedByID(context.Context, int32, int32) (*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) ClaimForPurge(context.Context, int32, int32) (*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) ListByEvent(context.Context, int32, int32, bool) ([]*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) FindByEventFingerprint(context.Context, int32, int32, string) (*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) UpdateProcessing(_ context.Context, _ int32, _ int32, patch *biz.MediaProcessingPatch) (*biz.Media, error) {
	if patch == nil {
		return f.media, nil
	}
	if patch.ProcessingStatus != "" {
		f.media.ProcessingStatus = patch.ProcessingStatus
	}
	if patch.ProcessingError != nil {
		f.media.ProcessingError = *patch.ProcessingError
	}
	if patch.ProcessedAt != nil {
		f.media.ProcessedAt = patch.ProcessedAt
	}
	if patch.PreviewKey != nil {
		f.media.PreviewKey = *patch.PreviewKey
	}
	if patch.ThumbnailKey != nil {
		f.media.ThumbnailKey = *patch.ThumbnailKey
	}
	if patch.CoverKey != nil {
		f.media.CoverKey = *patch.CoverKey
	}
	return f.media, nil
}
func (f *workerMediaRepoFake) SoftDelete(context.Context, int32, int32, time.Time, time.Time) (*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) SoftDeleteBatch(context.Context, int32, []int32, time.Time, time.Time) ([]*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) Restore(context.Context, int32, int32) (*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) PermanentlyDelete(context.Context, int32, int32) error { return nil }
func (f *workerMediaRepoFake) ListPurgeDue(context.Context, int32, time.Time, int) ([]*biz.Media, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) ListOwnersWithPurgeDue(context.Context, time.Time, int) ([]int32, error) {
	return nil, nil
}
func (f *workerMediaRepoFake) CountByEvent(context.Context, int32, int32, bool) (int64, error) {
	return 0, nil
}
func (f *workerMediaRepoFake) CountDeletedByEvent(context.Context, int32, int32) (int64, error) {
	return 0, nil
}

type workerStorageFake struct{ objects map[string][]byte }

func (f *workerStorageFake) IssueUploadGrant(context.Context, string, int64, string, time.Duration) (*storage.UploadGrant, error) {
	return nil, nil
}
func (f *workerStorageFake) HeadObject(_ context.Context, key string) (*storage.ObjectInfo, error) {
	b, ok := f.objects[key]
	if !ok {
		return nil, errors.New("not found")
	}
	return &storage.ObjectInfo{ObjectKey: key, SizeBytes: int64(len(b))}, nil
}
func (f *workerStorageFake) GetObject(_ context.Context, key string) (io.ReadCloser, *storage.ObjectInfo, error) {
	b, ok := f.objects[key]
	if !ok {
		return nil, nil, errors.New("not found")
	}
	return io.NopCloser(strings.NewReader(string(b))), &storage.ObjectInfo{ObjectKey: key, SizeBytes: int64(len(b))}, nil
}
func (f *workerStorageFake) PutObject(_ context.Context, key string, body io.Reader, _ int64, _ string) (*storage.ObjectInfo, error) {
	b, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	f.objects[key] = b
	return &storage.ObjectInfo{ObjectKey: key, SizeBytes: int64(len(b))}, nil
}
func (f *workerStorageFake) PresignGet(context.Context, string, time.Duration) (*storage.PresignedURL, error) {
	return nil, nil
}
func (f *workerStorageFake) DeleteObject(context.Context, string) error { return nil }

type workerImageFake struct{ err error }

func (f workerImageFake) Process(_ context.Context, _ string, outputDir string) (*processor.ImageProcessResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "thumbnail.jpg"), []byte("thumb"), 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "preview.jpg"), []byte("preview"), 0o600); err != nil {
		return nil, err
	}
	return &processor.ImageProcessResult{ThumbnailPath: filepath.Join(outputDir, "thumbnail.jpg"), PreviewPath: filepath.Join(outputDir, "preview.jpg")}, nil
}

func TestMediaWorkerProcessesImageJobIdempotently(t *testing.T) {
	media := &biz.Media{ID: 9, OwnerID: 7, OriginalKey: "lifevault/accounts/7/events/3/u/original/photo.jpg", SizeBytes: 7, MediaType: biz.MediaTypeImage, ProcessingStatus: biz.MediaProcessingStatusProcessing}
	jobs := &workerJobRepoFake{owner: 7, job: &biz.MediaProcessingJob{ID: 11, MediaID: 9, JobType: biz.MediaJobTypeImageThumbnail, Status: biz.MediaJobStatusPending, MaxAttempts: 3}}
	objects := &workerStorageFake{objects: map[string][]byte{media.OriginalKey: []byte("payload")}}
	w := NewMediaWorker(MediaWorkerOptions{Jobs: jobs, Medias: &workerMediaRepoFake{media: media}, Objects: objects, Images: workerImageFake{}, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), "worker-1"); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if jobs.job.Status != biz.MediaJobStatusSuccess {
		t.Fatalf("job status = %s", jobs.job.Status)
	}
	if media.ThumbnailKey != "lifevault/accounts/7/events/3/u/thumbnail.jpg" {
		t.Fatalf("thumbnail key = %s", media.ThumbnailKey)
	}
	if media.ProcessingStatus != biz.MediaProcessingStatusReady {
		t.Fatalf("media status = %s", media.ProcessingStatus)
	}
	if string(objects.objects[media.ThumbnailKey]) != "thumb" {
		t.Fatalf("stored derivative = %q", objects.objects[media.ThumbnailKey])
	}
}

func TestMediaWorkerFailureUsesSanitizedRetryState(t *testing.T) {
	media := &biz.Media{ID: 9, OwnerID: 7, OriginalKey: "lifevault/accounts/7/events/3/u/original/photo.jpg", SizeBytes: 7, MediaType: biz.MediaTypeImage}
	jobs := &workerJobRepoFake{owner: 7, job: &biz.MediaProcessingJob{ID: 11, MediaID: 9, JobType: biz.MediaJobTypeImageThumbnail, Status: biz.MediaJobStatusPending, Attempts: 0, MaxAttempts: 3}}
	objects := &workerStorageFake{objects: map[string][]byte{media.OriginalKey: []byte("payload")}}
	w := NewMediaWorker(MediaWorkerOptions{Jobs: jobs, Medias: &workerMediaRepoFake{media: media}, Objects: objects, Images: workerImageFake{err: errors.New("permanent secret and signed URL")}, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), "worker-1"); err == nil {
		t.Fatal("RunOnce() error = nil")
	}
	if jobs.job.Status != biz.MediaJobStatusPending || jobs.job.Attempts != 1 {
		t.Fatalf("retry state = status %s attempts %d", jobs.job.Status, jobs.job.Attempts)
	}
	if jobs.job.LastError != "processing failed" {
		t.Fatalf("last error leaked details: %q", jobs.job.LastError)
	}
}

func TestDerivativeKeyUsesUploadPrefix(t *testing.T) {
	got := derivativeKey("prefix/accounts/1/events/2/u/original/source.mp4", "cover.jpg")
	if got != "prefix/accounts/1/events/2/u/cover.jpg" {
		t.Fatalf("derivative key = %q", got)
	}
}
