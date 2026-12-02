package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/go-kratos/kratos/v2/log"
	"image/jpeg"
	"io"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/processor"
	"lifevault-service/internal/storage"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type coverProcessor interface {
	ProcessCover(context.Context, string, string) (string, error)
}
type MediaWorkerV2 struct {
	Jobs           biz.MediaLeaseRepo
	Medias         biz.MediaRepo
	Objects        storage.DerivativeStorage
	Images, Videos coverProcessor
	Options        MediaV2Options
	Logger         log.Logger
	// Nonzero filters are intended for controlled acceptance only.
	OwnerID   int32
	lastOwner int32
}

func (w *MediaWorkerV2) event(name string, job *biz.MediaLease) {
	logger := log.NewHelper(nonNilLogger(w.Logger))
	if job == nil {
		logger.Infow("event", name)
		return
	}
	logger.Infow("event", name, "job_id", job.ID, "media_id", job.MediaID, "attempt", job.Attempts)
}
func (w *MediaWorkerV2) Run(ctx context.Context, worker string, once bool) error {
	if err := w.Options.Validate(); err != nil {
		return err
	}
	lock, err := lockTempRoot(w.Options.TempRoot)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := w.cleanup(ctx); err != nil {
		return err
	}
	// Startup readiness is independent of queue contents or successful media work.
	w.event("worker_initialized", nil)
	for {
		if err := w.RunOnce(ctx, worker); err != nil {
			w.event("worker_paused", nil)
			return err
		}
		if once {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
func (w *MediaWorkerV2) RunOnce(ctx context.Context, worker string) error {
	if err := w.Options.Validate(); err != nil {
		return err
	}
	if w.Jobs == nil || w.Medias == nil || w.Objects == nil || w.Images == nil || w.Videos == nil {
		return ErrWorkerUnavailable
	}
	if err := w.Options.checkDisk(); err != nil {
		w.event("disk_low", nil)
		return nil
	}
	owners, err := w.Jobs.ListMediaLeaseOwners(ctx)
	if err != nil {
		return err
	}
	// Start after the account served last time. Continuous uploads from one
	// account cannot monopolize every poll, including when there are >100 owners.
	for _, owner := range roundRobinOwners(owners, w.lastOwner) {
		if w.OwnerID != 0 && w.OwnerID != owner {
			continue
		}
		if err := w.Jobs.RecoverMediaLeases(ctx, owner); err != nil {
			return err
		}
		lease, err := w.Jobs.AcquireMediaLease(ctx, owner, worker, w.Options.Lease)
		if err != nil {
			return err
		}
		if lease == nil {
			continue
		}
		w.lastOwner = owner
		w.event("job_acquired", lease)
		return w.process(ctx, owner, lease)
	}
	return nil
}

func roundRobinOwners(owners []int32, last int32) []int32 {
	if len(owners) == 0 {
		return nil
	}
	start := sort.Search(len(owners), func(i int) bool { return owners[i] > last })
	ordered := make([]int32, 0, len(owners))
	ordered = append(ordered, owners[start:]...)
	ordered = append(ordered, owners[:start]...)
	return ordered
}
func (w *MediaWorkerV2) process(ctx context.Context, owner int32, lease *biz.MediaLease) error {
	// A separate lease context survives processing timeout while bounded result
	// persistence finishes. Losing the lease cancels processing immediately.
	leaseCtx, stopLease := context.WithCancel(ctx)
	defer stopLease()
	processCtx, cancel := context.WithTimeout(ctx, w.Options.Timeout)
	defer cancel()
	leaseErrors := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(w.Options.Heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-leaseCtx.Done():
				return
			case <-ticker.C:
				renewCtx, stop := context.WithTimeout(leaseCtx, w.Options.Heartbeat)
				err := w.Jobs.RenewMediaLease(renewCtx, owner, lease.ID, lease.LeaseToken, w.Options.Lease)
				stop()
				if err != nil {
					leaseErrors <- err
					cancel()
					return
				}
				free, err := freeDiskBytes(w.Options.TempRoot)
				if err != nil || free < w.Options.MinFreeBytes {
					if err == nil {
						err = fmt.Errorf("disk reserve exhausted")
					}
					leaseErrors <- err
					cancel()
					return
				}
			}
		}
	}()
	defer func() { stopLease(); <-done }()
	media, err := w.Medias.GetByID(processCtx, owner, lease.MediaID)
	if err != nil {
		return err
	}
	if media == nil {
		return w.fail(ctx, owner, lease, ErrJobConflict, false)
	}
	info, err := w.Objects.HeadObject(processCtx, media.OriginalKey)
	if err != nil {
		return w.fail(ctx, owner, lease, err, !isNotFound(err))
	}
	if info == nil || info.SizeBytes <= 0 || info.SizeBytes != media.SizeBytes || info.SizeBytes > w.Options.MaxOriginalBytes {
		return w.fail(ctx, owner, lease, fmt.Errorf("invalid source size"), false)
	}
	metadata := sourceMetadata(media, info)
	if lease.ResultKey != "" {
		existing, err := w.Objects.HeadObject(processCtx, lease.ResultKey)
		if err != nil && !isNotFound(err) {
			return w.fail(ctx, owner, lease, err, true)
		}
		if reusableCover(existing, metadata, w.Options.MaxCoverBytes) {
			w.event("result_reused", lease)
			return w.save(ctx, owner, lease, existing)
		}
	}
	name := "thumbnail.jpg"
	p := w.Images
	if media.MediaType == "video" {
		name = "cover.jpg"
		p = w.Videos
	}
	key := derivativeKey(media.OriginalKey, "derived/v2/"+lease.LeaseToken+"/"+name)
	if err := w.Jobs.SetMediaLeaseResult(processCtx, owner, lease.ID, lease.LeaseToken, key); err != nil {
		return err
	}
	lease.ResultKey = key
	dir, err := os.MkdirTemp(w.Options.TempRoot, fmt.Sprintf("job-%d-%d-%s-", owner, lease.ID, lease.LeaseToken))
	if err != nil {
		return w.fail(ctx, owner, lease, err, true)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			w.event("cleanup_failed", lease)
		}
	}()
	input := filepath.Join(dir, "original"+filepath.Ext(media.OriginalKey))
	w.event("original_get_started", lease)
	body, download, err := w.Objects.GetObject(processCtx, media.OriginalKey)
	if err != nil {
		return w.fail(ctx, owner, lease, err, !isNotFound(err))
	}
	if body == nil {
		return w.fail(ctx, owner, lease, ErrWorkerUnavailable, true)
	}
	if download == nil || download.SizeBytes != info.SizeBytes || download.ETag != info.ETag {
		body.Close()
		return w.fail(ctx, owner, lease, fmt.Errorf("source changed"), false)
	}
	if err := writeObject(input, body, info.SizeBytes); err != nil {
		return w.fail(ctx, owner, lease, err, true)
	}
	log.NewHelper(nonNilLogger(w.Logger)).Infow("event", "original_get_completed", "job_id", lease.ID, "media_id", lease.MediaID, "attempt", lease.Attempts, "bytes", info.SizeBytes, "cos_request_id", download.RequestID)
	output, err := p.ProcessCover(processCtx, input, filepath.Join(dir, "output"))
	if err != nil {
		select {
		case lost := <-leaseErrors:
			return lost
		default:
		}
		retry := errors.Is(err, context.DeadlineExceeded) || errors.Is(err, processor.ErrImageProcessTimeout) || errors.Is(err, processor.ErrVideoProcessTimeout)
		return w.fail(ctx, owner, lease, err, retry)
	}
	select {
	case lost := <-leaseErrors:
		return lost
	default:
	}
	file, err := os.Open(output)
	if err != nil {
		return w.fail(ctx, owner, lease, err, false)
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	if stat.Size() <= 0 || stat.Size() > w.Options.MaxCoverBytes {
		return w.fail(ctx, owner, lease, fmt.Errorf("cover size invalid"), false)
	}
	decoded, err := jpeg.DecodeConfig(file)
	if err != nil || decoded.Width != 480 || decoded.Height != 480 {
		return w.fail(ctx, owner, lease, fmt.Errorf("cover format invalid"), false)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := w.Jobs.RenewMediaLease(processCtx, owner, lease.ID, lease.LeaseToken, w.Options.Lease); err != nil {
		return err
	}
	result, err := w.Objects.PutDerivative(processCtx, key, file, stat.Size(), metadata)
	if err != nil {
		return w.fail(ctx, owner, lease, err, true)
	}
	if result == nil {
		return fmt.Errorf("missing upload result")
	}
	result.SizeBytes = stat.Size()
	return w.save(ctx, owner, lease, result)
}
func sourceMetadata(media *biz.Media, source *storage.ObjectInfo) map[string]string {
	sum := sha256.Sum256([]byte(media.OriginalKey))
	return map[string]string{"source-key": hex.EncodeToString(sum[:]), "source-etag": source.ETag, "source-size": strconv.FormatInt(source.SizeBytes, 10), "media-id": strconv.Itoa(int(media.ID)), "processor": "cover-v2-480-q80", "width": "480", "height": "480"}
}
func reusableCover(info *storage.ObjectInfo, want map[string]string, max int64) bool {
	if info == nil || info.SizeBytes <= 0 || info.SizeBytes > max || info.ContentType != "image/jpeg" {
		return false
	}
	for key, value := range want {
		if info.Metadata[key] != value {
			return false
		}
	}
	return true
}
func (w *MediaWorkerV2) save(ctx context.Context, owner int32, lease *biz.MediaLease, info *storage.ObjectInfo) error {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		last = w.Jobs.CompleteMediaLease(saveCtx, owner, lease.ID, lease.LeaseToken, info.ETag, info.SizeBytes)
		if last == nil {
			w.event("job_succeeded", lease)
			return nil
		}
		actual, err := w.Jobs.GetMediaLease(saveCtx, owner, lease.ID)
		if err == nil && actual != nil && actual.Status == "success" && actual.ResultKey == lease.ResultKey {
			return nil
		}
		if err == nil && actual != nil && (actual.Status != "running" || actual.LeaseToken != lease.LeaseToken) {
			return last
		}
		select {
		case <-saveCtx.Done():
			return last
		case <-time.After(time.Duration(attempt+1) * 100 * time.Millisecond):
		}
	}
	w.event("state_write_failed", lease)
	return last
}
func (w *MediaWorkerV2) fail(ctx context.Context, owner int32, lease *biz.MediaLease, cause error, retry bool) error {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		err = w.Jobs.FailMediaLease(saveCtx, owner, lease.ID, lease.LeaseToken, sanitizeWorkerError(cause), retry)
		if err == nil {
			if retry && lease.Attempts < lease.MaxAttempts {
				w.event("retry_scheduled", lease)
			} else {
				w.event("job_failed", lease)
			}
			return nil
		}
		actual, readErr := w.Jobs.GetMediaLease(saveCtx, owner, lease.ID)
		if readErr == nil && actual != nil && (actual.Status == "failed" || actual.Status == "retry_wait") {
			return nil
		}
		select {
		case <-saveCtx.Done():
			return err
		case <-time.After(time.Duration(attempt+1) * 100 * time.Millisecond):
		}
	}
	w.event("state_write_failed", lease)
	return err
}
func (w *MediaWorkerV2) cleanup(ctx context.Context) error {
	entries, err := os.ReadDir(w.Options.TempRoot)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "job-") {
			continue
		}
		parts := strings.SplitN(entry.Name(), "-", 4)
		if len(parts) != 4 {
			continue
		}
		owner, e1 := strconv.ParseInt(parts[1], 10, 32)
		id, e2 := strconv.ParseInt(parts[2], 10, 32)
		if e1 != nil || e2 != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if time.Since(info.ModTime()) < w.Options.Retention {
			continue
		}
		job, err := w.Jobs.GetMediaLease(ctx, int32(owner), int32(id))
		if err != nil {
			return err
		}
		if job != nil && job.Status == "running" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(w.Options.TempRoot, entry.Name())); err != nil {
			w.event("cleanup_failed", job)
			return err
		}
	}
	return nil
}
