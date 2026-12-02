package worker

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/processor"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
)

var (
	ErrWorkerUnavailable = errors.New("media worker dependency unavailable")
	ErrJobConflict       = errors.New("media job state changed")
)

type MediaWorker struct {
	jobs        biz.MediaJobRepo
	medias      biz.MediaRepo
	objects     storage.ObjectStorage
	images      imageProcessor
	videos      videoProcessor
	concurrency int
	poll        time.Duration
	lease       time.Duration
	taskTimeout time.Duration
	log         *log.Helper
}

type imageProcessor interface {
	Process(context.Context, string, string) (*processor.ImageProcessResult, error)
}

type videoProcessor interface {
	Process(context.Context, string, string) (*processor.VideoProcessResult, error)
}

type MediaWorkerOptions struct {
	Jobs    biz.MediaJobRepo
	Medias  biz.MediaRepo
	Objects storage.ObjectStorage
	Images  imageProcessor
	Videos  videoProcessor
	Config  *conf.Worker
	Logger  log.Logger
}

func NewMediaWorker(options MediaWorkerOptions) *MediaWorker {
	concurrency := 1
	poll := 2 * time.Second
	lease := 5 * time.Minute
	taskTimeout := 10 * time.Minute
	if options.Config != nil {
		if options.Config.GetConcurrency() > 0 {
			concurrency = int(options.Config.GetConcurrency())
		}
		if options.Config.GetPollInterval() != nil && options.Config.GetPollInterval().AsDuration() > 0 {
			poll = options.Config.GetPollInterval().AsDuration()
		}
		if options.Config.GetLeaseTtl() != nil && options.Config.GetLeaseTtl().AsDuration() > 0 {
			lease = options.Config.GetLeaseTtl().AsDuration()
		}
		if options.Config.GetTaskTimeout() != nil && options.Config.GetTaskTimeout().AsDuration() > 0 {
			taskTimeout = options.Config.GetTaskTimeout().AsDuration()
		}
	}
	return &MediaWorker{
		jobs: options.Jobs, medias: options.Medias, objects: options.Objects,
		images: options.Images, videos: options.Videos, concurrency: concurrency,
		poll: poll, lease: lease, taskTimeout: taskTimeout,
		log: log.NewHelper(nonNilLogger(options.Logger)),
	}
}

func nonNilLogger(logger log.Logger) log.Logger {
	if logger == nil {
		return log.DefaultLogger
	}
	return logger
}

// Run starts the polling loop. It exits cleanly when ctx is cancelled.
func (w *MediaWorker) Run(ctx context.Context, workerID string) error {
	if w == nil || w.jobs == nil || w.medias == nil || w.objects == nil {
		return ErrWorkerUnavailable
	}
	if strings.TrimSpace(workerID) == "" {
		workerID = randomWorkerID()
	}
	ticker := time.NewTicker(w.poll)
	defer ticker.Stop()
	for {
		if err := w.RunOnce(ctx, workerID); err != nil && !errors.Is(err, context.Canceled) {
			w.log.Errorw("msg", "media worker poll failed", "operation", "run_once")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// RunOnce claims and processes at most concurrency jobs. Owner IDs are
// enumerated by a dedicated repository method; each claim remains owner
// scoped, so a stale or malicious ID cannot cross account boundaries.
func (w *MediaWorker) RunOnce(ctx context.Context, workerID string) error {
	if w == nil || w.jobs == nil {
		return ErrWorkerUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	owners, err := w.jobs.ListOwnersWithRunnableJobs(ctx, time.Now().UTC(), w.lease, w.concurrency)
	if err != nil {
		return err
	}
	var firstErr error
	for _, ownerID := range owners {
		job, claimErr := w.jobs.AcquireNextRunnable(ctx, ownerID, time.Now().UTC(), w.lease, workerID)
		if claimErr != nil {
			if firstErr == nil {
				firstErr = claimErr
			}
			continue
		}
		if job == nil {
			continue
		}
		if err := w.processJob(ctx, ownerID, job); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (w *MediaWorker) processJob(ctx context.Context, ownerID int32, job *biz.MediaProcessingJob) error {
	if job == nil || w.medias == nil || w.objects == nil {
		return ErrWorkerUnavailable
	}
	media, err := w.medias.GetByID(ctx, ownerID, job.MediaID)
	if err != nil {
		return w.failJob(ctx, ownerID, job, err)
	}
	if media == nil || media.OriginalKey == "" {
		return w.failJob(ctx, ownerID, job, ErrJobConflict)
	}
	processCtx, cancel := context.WithTimeout(ctx, w.taskTimeout)
	defer cancel()
	workDir, err := os.MkdirTemp("", "lifevault-worker-")
	if err != nil {
		return w.failJob(ctx, ownerID, job, ErrWorkerUnavailable)
	}
	defer os.RemoveAll(workDir)
	inputPath := filepath.Join(workDir, "original")
	body, info, err := w.objects.GetObject(processCtx, media.OriginalKey)
	if err != nil {
		return w.failJob(ctx, ownerID, job, err)
	}
	if body == nil {
		return w.failJob(ctx, ownerID, job, ErrWorkerUnavailable)
	}
	if err := writeObject(inputPath, body, media.SizeBytes); err != nil {
		return w.failJob(ctx, ownerID, job, err)
	}
	outputDir := filepath.Join(workDir, "output")
	if err := os.MkdirAll(outputDir, 0o700); err != nil {
		return w.failJob(ctx, ownerID, job, err)
	}
	_ = info // size/content type are checked by the storage adapter and media metadata.

	derivedKey, outputPath, outputType, err := w.processDerivative(processCtx, media, job, inputPath, outputDir)
	if err != nil {
		return w.failJob(ctx, ownerID, job, err)
	}
	if derivedKey == "" || outputPath == "" {
		return w.failJob(ctx, ownerID, job, ErrWorkerUnavailable)
	}
	if head, headErr := w.objects.HeadObject(processCtx, derivedKey); headErr != nil && !isNotFound(headErr) {
		return w.failJob(ctx, ownerID, job, headErr)
	} else if head == nil || head.SizeBytes == 0 {
		file, openErr := os.Open(outputPath)
		if openErr != nil {
			return w.failJob(ctx, ownerID, job, openErr)
		}
		stat, statErr := file.Stat()
		if statErr == nil {
			_, statErr = w.objects.PutObject(processCtx, derivedKey, file, stat.Size(), outputType)
		}
		_ = file.Close()
		if statErr != nil {
			return w.failJob(ctx, ownerID, job, statErr)
		}
	}

	patch := &biz.MediaProcessingPatch{}
	switch job.JobType {
	case biz.MediaJobTypeImageThumbnail:
		patch.ThumbnailKey = &derivedKey
	case biz.MediaJobTypeImagePreview, biz.MediaJobTypeVideoPreview:
		patch.PreviewKey = &derivedKey
	case biz.MediaJobTypeVideoCover:
		patch.CoverKey = &derivedKey
	default:
		return w.failJob(ctx, ownerID, job, ErrJobConflict)
	}
	patch.ProcessingStatus = biz.MediaProcessingStatusProcessing
	if _, err := w.medias.UpdateProcessing(ctx, ownerID, media.ID, patch); err != nil {
		return w.failJob(ctx, ownerID, job, err)
	}
	if _, err := w.jobs.MarkSucceeded(ctx, ownerID, job.ID, job.LockedBy, time.Now().UTC()); err != nil {
		return err
	}
	return w.maybeMarkReady(ctx, ownerID, media.ID)
}

func (w *MediaWorker) processDerivative(ctx context.Context, media *biz.Media, job *biz.MediaProcessingJob, inputPath, outputDir string) (string, string, string, error) {
	switch job.JobType {
	case biz.MediaJobTypeImageThumbnail, biz.MediaJobTypeImagePreview:
		if w.images == nil {
			return "", "", "", ErrWorkerUnavailable
		}
		result, err := w.images.Process(ctx, inputPath, outputDir)
		if err != nil || result == nil {
			return "", "", "", errOr(err, ErrWorkerUnavailable)
		}
		if job.JobType == biz.MediaJobTypeImageThumbnail {
			return derivativeKey(media.OriginalKey, "thumbnail.jpg"), result.ThumbnailPath, "image/jpeg", nil
		}
		return derivativeKey(media.OriginalKey, "preview.jpg"), result.PreviewPath, "image/jpeg", nil
	case biz.MediaJobTypeVideoPreview, biz.MediaJobTypeVideoCover:
		if w.videos == nil {
			return "", "", "", ErrWorkerUnavailable
		}
		result, err := w.videos.Process(ctx, inputPath, outputDir)
		if err != nil || result == nil {
			return "", "", "", errOr(err, ErrWorkerUnavailable)
		}
		if job.JobType == biz.MediaJobTypeVideoCover {
			return derivativeKey(media.OriginalKey, "cover.jpg"), result.CoverPath, "image/jpeg", nil
		}
		return derivativeKey(media.OriginalKey, "preview.mp4"), result.PreviewPath, "video/mp4", nil
	default:
		return "", "", "", ErrJobConflict
	}
}

func (w *MediaWorker) maybeMarkReady(ctx context.Context, ownerID, mediaID int32) error {
	jobs, err := w.jobs.ListByMediaID(ctx, ownerID, mediaID)
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		return nil
	}
	for _, job := range jobs {
		if job == nil || job.Status != biz.MediaJobStatusSuccess {
			return nil
		}
	}
	now := time.Now().UTC()
	_, err = w.medias.UpdateProcessing(ctx, ownerID, mediaID, &biz.MediaProcessingPatch{ProcessingStatus: biz.MediaProcessingStatusReady, ProcessedAt: &now})
	return err
}

func (w *MediaWorker) failJob(ctx context.Context, ownerID int32, job *biz.MediaProcessingJob, cause error) error {
	if job == nil || w.jobs == nil {
		return cause
	}
	lastError := sanitizeWorkerError(cause)
	now := time.Now().UTC()
	var nextRunAt *time.Time
	if job.Attempts+1 < job.MaxAttempts {
		next := now.Add(backoffDuration(job.Attempts))
		nextRunAt = &next
	}
	_, err := w.jobs.MarkFailed(ctx, ownerID, job.ID, job.LockedBy, lastError, now, nextRunAt)
	if err != nil && !errors.Is(err, ErrJobConflict) {
		return err
	}
	if nextRunAt == nil && w.medias != nil {
		message := lastError
		_, _ = w.medias.UpdateProcessing(ctx, ownerID, job.MediaID, &biz.MediaProcessingPatch{ProcessingStatus: biz.MediaProcessingStatusFailed, ProcessingError: &message})
	}
	return cause
}

func writeObject(path string, body io.ReadCloser, expectedSize int64) error {
	defer body.Close()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(file, io.LimitReader(body, expectedSize+1))
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if expectedSize > 0 && n != expectedSize {
		return fmt.Errorf("object size mismatch")
	}
	return nil
}

func derivativeKey(original, name string) string {
	if idx := strings.LastIndex(original, "/original/"); idx >= 0 {
		return original[:idx] + "/" + name
	}
	if idx := strings.LastIndex(original, "/"); idx >= 0 {
		return original[:idx] + "/" + name
	}
	return name
}

func backoffDuration(attempts int32) time.Duration {
	if attempts < 0 {
		attempts = 0
	}
	if attempts > 5 {
		attempts = 5
	}
	return time.Duration(1<<attempts) * time.Minute
}

func sanitizeWorkerError(err error) string {
	switch {
	case err == nil:
		return "processing failed"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "processing timeout"
	default:
		return "processing failed"
	}
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	if httpErr := httpErrors.FromError(err); httpErr != nil && httpErr.Code == httpErrors.ErrNotFound.Code {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "not found")
}

func errOr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

func randomWorkerID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "media-worker"
	}
	return fmt.Sprintf("media-worker-%x", buf)
}
