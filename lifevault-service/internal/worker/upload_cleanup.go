package worker

import (
	"context"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
)

type ExpiredUploadRepo interface {
	ListCleanupCandidatesPage(context.Context, string, int) ([]*biz.MediaUploadSession, error)
	ExpireIssued(context.Context, string) (bool, error)
	IsObjectReferenced(context.Context, string) (bool, error)
	DeleteCleaned(context.Context, string) error
}

type UploadCleanupWorker struct {
	Sessions ExpiredUploadRepo
	Objects  storage.ObjectStorage
	Batch    int
	Logger   log.Logger
	lastID   string
}

func (w *UploadCleanupWorker) RunOnce(ctx context.Context) error {
	if w == nil || w.Sessions == nil || w.Objects == nil {
		return ErrWorkerUnavailable
	}
	batch := w.Batch
	if batch <= 0 {
		batch = 50
	}
	sessions, err := w.Sessions.ListCleanupCandidatesPage(ctx, w.lastID, batch)
	if err != nil {
		return err
	}
	if len(sessions) == 0 && w.lastID != "" {
		w.lastID = ""
		sessions, err = w.Sessions.ListCleanupCandidatesPage(ctx, "", batch)
		if err != nil {
			return err
		}
	}
	var firstErr error
	for _, session := range sessions {
		if session == nil {
			continue
		}
		w.lastID = session.ID
		if session.Status == biz.MediaUploadSessionStatusIssued {
			claimed, err := w.Sessions.ExpireIssued(ctx, session.ID)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if !claimed {
				continue
			}
		}
		referenced, err := w.Sessions.IsObjectReferenced(ctx, session.ObjectKey)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if !referenced {
			if err := w.Objects.DeleteObject(ctx, session.ObjectKey); err != nil && !isNotFound(err) {
				log.NewHelper(nonNilLogger(w.Logger)).Errorw("msg", "expired upload object cleanup failed", "upload_id", session.ID)
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
		}
		if err := w.Sessions.DeleteCleaned(ctx, session.ID); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}
