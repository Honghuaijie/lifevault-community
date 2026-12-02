package worker

import (
	"context"
	"errors"
	"time"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
)

type RecycleWorker struct {
	medias      RecycleMediaRepo
	events      RecycleEventRepo
	jobs        recycleLeaseChecker
	objects     storage.ObjectStorage
	batch       int
	log         *log.Helper
	lastMediaID int32
	lastEventID int32
}

type RecycleMediaRepo interface {
	ListPurgeDuePage(context.Context, time.Time, int32, int) ([]*biz.Media, error)
	ClaimForPurge(context.Context, int32, int32) (*biz.Media, error)
	PermanentlyDelete(context.Context, int32, int32) error
}

type RecycleWorkerOptions struct {
	Medias  RecycleMediaRepo
	Events  RecycleEventRepo
	Jobs    recycleLeaseChecker
	Objects storage.ObjectStorage
	Batch   int
	Logger  log.Logger
}

type recycleLeaseChecker interface {
	HasActiveMediaLease(context.Context, int32, int32) (bool, error)
}

type RecycleEventRepo interface {
	ListDueDeletedEventsPage(context.Context, int32, int) ([]*biz.Event, error)
	PurgeDueEvent(context.Context, int32, int32) error
}

func NewRecycleWorker(options RecycleWorkerOptions) *RecycleWorker {
	batch := options.Batch
	if batch <= 0 {
		batch = 50
	}
	return &RecycleWorker{medias: options.Medias, events: options.Events, jobs: options.Jobs, objects: options.Objects, batch: batch, log: log.NewHelper(nonNilLogger(options.Logger))}
}

// RunOnce purges one bounded page of media and events. Database metadata is removed only
// after every original/derived object delete has succeeded (NotFound is
// idempotent), so a transient COS failure leaves a retryable tombstone.
func (w *RecycleWorker) RunOnce(ctx context.Context, before time.Time) error {
	if w == nil || w.medias == nil || w.jobs == nil || w.objects == nil {
		return ErrWorkerUnavailable
	}
	var firstErr error
	// Match the former upper bound of batch owners × batch media, while
	// advancing globally past failed rows instead of repeating the first page.
	for page := 0; page < min(w.batch, 50); page++ {
		items, err := w.medias.ListPurgeDuePage(ctx, before, w.lastMediaID, w.batch)
		if err == nil && len(items) == 0 && page == 0 && w.lastMediaID != 0 {
			w.lastMediaID = 0
			items, err = w.medias.ListPurgeDuePage(ctx, before, 0, w.batch)
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		for _, media := range items {
			if media == nil {
				continue
			}
			w.lastMediaID = media.ID
			if err := w.purgeMedia(ctx, media.OwnerID, media); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if len(items) < w.batch {
			break
		}
	}
	if w.events != nil {
		events, err := w.events.ListDueDeletedEventsPage(ctx, w.lastEventID, w.batch)
		if err == nil && len(events) == 0 && w.lastEventID != 0 {
			w.lastEventID = 0
			events, err = w.events.ListDueDeletedEventsPage(ctx, 0, w.batch)
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			for _, event := range events {
				if event == nil {
					continue
				}
				w.lastEventID = event.ID
				if err := w.events.PurgeDueEvent(ctx, event.OwnerID, event.ID); err != nil && firstErr == nil {
					firstErr = err
				}
			}
		}
	}
	return firstErr
}

func (w *RecycleWorker) purgeMedia(ctx context.Context, ownerID int32, media *biz.Media) error {
	claimed, err := w.medias.ClaimForPurge(ctx, ownerID, media.ID)
	if err != nil {
		return err
	}
	if claimed == nil {
		return nil
	}
	media = claimed
	active, err := w.jobs.HasActiveMediaLease(ctx, ownerID, media.ID)
	if err != nil {
		return err
	}
	if active {
		return errors.New("media processing lease is still active")
	}
	for _, key := range recycleObjectKeys(media) {
		if key == "" {
			continue
		}
		if err := w.objects.DeleteObject(ctx, key); err != nil && !isNotFound(err) {
			w.log.Errorw("msg", "recycle object delete failed", "operation", "delete_object")
			return err
		}
	}
	if err := storage.DeleteMediaDerivatives(ctx, w.objects, media.OriginalKey); err != nil {
		return err
	}
	return w.medias.PermanentlyDelete(ctx, ownerID, media.ID)
}

func recycleObjectKeys(media *biz.Media) []string {
	if media == nil {
		return nil
	}
	return []string{media.OriginalKey, media.PreviewKey, media.ThumbnailKey, media.CoverKey}
}

func isRetryableRecycleError(err error) bool {
	return err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}
