package biz

import (
	"context"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	authctx "lifevault-service/internal/auth"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/paging"

	"github.com/go-kratos/kratos/v2/log"
)

type Event struct {
	CoverMediaID int32
	ID           int32
	OwnerID      int32
	PlanID       int32
	Name         string
	EventDate    time.Time
	Location     string
	NoteJSON     string
	DeletedAt    *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type EventRepo interface {
	SetCover(context.Context, int32, int32, int32) (*Event, error)
	Create(context.Context, int32, *Event) (*Event, error)
	GetByID(context.Context, int32, int32) (*Event, error)
	GetDeletedByID(context.Context, int32, int32) (*Event, error)
	ListByPlan(context.Context, int32, int32) ([]*Event, error)
	ListDeleted(context.Context, int32) ([]*Event, error)
	CountDeleted(context.Context, int32) (int64, error)
	Update(context.Context, int32, *Event) (*Event, error)
	Move(context.Context, int32, int32, int32) (*Event, error)
	SoftDelete(context.Context, int32, int32, time.Time) error
	Restore(context.Context, int32, int32) (*Event, error)
	PermanentlyDelete(context.Context, int32, int32) error
}

type EventUsecase struct {
	covers CoverRepo
	events EventRepo
	plans  PlanRepo
	media  MediaRepo
	jobs   MediaJobRepo
	tx     Transaction
	log    *log.Helper
}

func NewEventUsecaseWithCovers(events EventRepo, plans PlanRepo, tx Transaction, media MediaRepo, jobs MediaJobRepo, covers CoverRepo, logger log.Logger) *EventUsecase {
	uc := newEventUsecase(events, plans, tx, media, jobs, logger)
	uc.covers = covers
	return uc
}

func NewEventUsecase(events EventRepo, plans PlanRepo, tx Transaction, logger log.Logger) *EventUsecase {
	return newEventUsecase(events, plans, tx, nil, nil, logger)
}

// NewEventUsecaseWithMedia keeps the media guard enabled for focused tests and
// callers that do not manage media processing jobs.
func NewEventUsecaseWithMedia(events EventRepo, plans PlanRepo, tx Transaction, media MediaRepo, logger log.Logger) *EventUsecase {
	return newEventUsecase(events, plans, tx, media, nil, logger)
}

// NewEventUsecaseWithMediaAndJobs is the production provider so restoring an
// event also resumes retryable media work that was paused when it was deleted.
func NewEventUsecaseWithMediaAndJobs(events EventRepo, plans PlanRepo, tx Transaction, media MediaRepo, jobs MediaJobRepo, logger log.Logger) *EventUsecase {
	return newEventUsecase(events, plans, tx, media, jobs, logger)
}

func newEventUsecase(events EventRepo, plans PlanRepo, tx Transaction, media MediaRepo, jobs MediaJobRepo, logger log.Logger) *EventUsecase {
	return &EventUsecase{
		events: events,
		plans:  plans,
		media:  media,
		jobs:   jobs,
		tx:     tx,
		log:    log.NewHelper(logger),
	}
}

type eventRowLocker interface {
	GetByIDForUpdate(context.Context, int32, int32) (*Event, error)
	GetDeletedByIDForUpdate(context.Context, int32, int32) (*Event, error)
}

func getEventByIDForUpdate(ctx context.Context, repo EventRepo, ownerID, id int32) (*Event, error) {
	if locker, ok := repo.(eventRowLocker); ok {
		return locker.GetByIDForUpdate(ctx, ownerID, id)
	}
	return repo.GetByID(ctx, ownerID, id)
}

func getDeletedEventByIDForUpdate(ctx context.Context, repo EventRepo, ownerID, id int32) (*Event, error) {
	if locker, ok := repo.(eventRowLocker); ok {
		return locker.GetDeletedByIDForUpdate(ctx, ownerID, id)
	}
	return repo.GetDeletedByID(ctx, ownerID, id)
}

type pausedMediaJobResumer interface {
	ResumePausedForRestore(context.Context, int32, int32, time.Time) error
}

func (uc *EventUsecase) resumePausedMediaJobs(ctx context.Context, ownerID, mediaID int32, now time.Time) error {
	if resumer, ok := uc.jobs.(pausedMediaJobResumer); ok {
		return resumer.ResumePausedForRestore(ctx, ownerID, mediaID, now)
	}
	return nil
}

func (uc *EventUsecase) CreateEvent(ctx context.Context, event *Event) (*v1.CreateEventReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	var data *v1.CreateEventReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		plan, err := uc.plans.GetByID(txCtx, ownerID, event.PlanID)
		if err != nil {
			return err
		}
		if plan == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}

		created, err := uc.events.Create(txCtx, ownerID, event)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := uc.plans.Touch(txCtx, ownerID, event.PlanID, now); err != nil {
			return err
		}
		data = &v1.CreateEventReply_Data{Event: toEventInfo(created)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (uc *EventUsecase) GetEvent(ctx context.Context, id int32) (*v1.GetEventReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	event, err := uc.events.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	info := toEventInfo(event)
	if err := uc.addCovers(ctx, ownerID, []*v1.EventInfo{info}); err != nil {
		return nil, err
	}
	return &v1.GetEventReply_Data{Event: info}, nil
}

func (uc *EventUsecase) ListEvents(ctx context.Context, planID int32) (*v1.ListEventsReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := uc.plans.GetByID(ctx, ownerID, planID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}

	events, err := uc.events.ListByPlan(ctx, ownerID, planID)
	if err != nil {
		return nil, err
	}
	total, err := uc.plans.CountEvents(ctx, ownerID, planID, false)
	if err != nil {
		return nil, err
	}
	events, next := paging.Trim(ctx, events, func(event *Event) (time.Time, int32) { return event.EventDate, event.ID })
	items := make([]*v1.EventInfo, 0, len(events))
	for _, event := range events {
		items = append(items, toEventInfo(event))
	}
	if err := uc.addCovers(ctx, ownerID, items); err != nil {
		return nil, err
	}
	return &v1.ListEventsReply_Data{
		Items:         items,
		Total:         int32(total),
		NextPageToken: next,
	}, nil
}

func (uc *EventUsecase) UpdateEvent(ctx context.Context, event *Event) (*v1.UpdateEventReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	var data *v1.UpdateEventReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		existing, err := uc.events.GetByID(txCtx, ownerID, event.ID)
		if err != nil {
			return err
		}
		if existing == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		existing.Name = event.Name
		existing.EventDate = event.EventDate
		existing.Location = event.Location
		existing.NoteJSON = event.NoteJSON

		updated, err := uc.events.Update(txCtx, ownerID, existing)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := uc.plans.Touch(txCtx, ownerID, existing.PlanID, now); err != nil {
			return err
		}
		data = &v1.UpdateEventReply_Data{Event: toEventInfo(updated)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (uc *EventUsecase) MoveEvent(ctx context.Context, id int32, targetPlanID int32) (*v1.MoveEventReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	var data *v1.MoveEventReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		existing, err := getEventByIDForUpdate(txCtx, uc.events, ownerID, id)
		if err != nil {
			return err
		}
		if existing == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		sourcePlan, err := uc.plans.GetByID(txCtx, ownerID, existing.PlanID)
		if err != nil {
			return err
		}
		if sourcePlan == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		targetPlan, err := uc.plans.GetByID(txCtx, ownerID, targetPlanID)
		if err != nil {
			return err
		}
		if targetPlan == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}

		moved, err := uc.events.Move(txCtx, ownerID, id, targetPlanID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := uc.plans.Touch(txCtx, ownerID, existing.PlanID, now); err != nil {
			return err
		}
		if targetPlanID != existing.PlanID {
			if err := uc.plans.Touch(txCtx, ownerID, targetPlanID, now); err != nil {
				return err
			}
		}
		data = &v1.MoveEventReply_Data{Event: toEventInfo(moved)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (uc *EventUsecase) DeleteEvent(ctx context.Context, id int32) (*v1.DeleteEventReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	var data *v1.DeleteEventReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		existing, err := getEventByIDForUpdate(txCtx, uc.events, ownerID, id)
		if err != nil {
			return err
		}
		if existing == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		deletedAt := time.Now().UTC()
		if uc.media != nil {
			activeMedia, err := uc.media.ListByEvent(txCtx, ownerID, id, false)
			if err != nil {
				return err
			}
			mediaIDs := make([]int32, 0, len(activeMedia))
			for _, item := range activeMedia {
				if item != nil {
					mediaIDs = append(mediaIDs, item.ID)
				}
			}
			if len(mediaIDs) > 0 {
				if _, err := uc.media.SoftDeleteBatch(txCtx, ownerID, mediaIDs, deletedAt, deletedAt.Add(30*24*time.Hour)); err != nil {
					return err
				}
			}
		}
		if err := uc.events.SoftDelete(txCtx, ownerID, id, deletedAt); err != nil {
			return err
		}
		if err := uc.plans.Touch(txCtx, ownerID, existing.PlanID, deletedAt); err != nil {
			return err
		}
		existing.DeletedAt = &deletedAt
		data = &v1.DeleteEventReply_Data{Event: toDeletedEventInfo(existing)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (uc *EventUsecase) ListDeletedEvents(ctx context.Context) (*v1.ListDeletedEventsReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	events, err := uc.events.ListDeleted(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	total, err := uc.events.CountDeleted(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	events, next := paging.Trim(ctx, events, func(event *Event) (time.Time, int32) { return *event.DeletedAt, event.ID })
	items := make([]*v1.DeletedEventInfo, 0, len(events))
	for _, event := range events {
		items = append(items, toDeletedEventInfo(event))
	}
	return &v1.ListDeletedEventsReply_Data{
		Items:         items,
		Total:         int32(total),
		NextPageToken: next,
	}, nil
}

func (uc *EventUsecase) RestoreEvent(ctx context.Context, id int32) (*v1.RestoreEventReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	var data *v1.RestoreEventReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		deletedEvent, err := getDeletedEventByIDForUpdate(txCtx, uc.events, ownerID, id)
		if err != nil {
			return err
		}
		if deletedEvent == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		plan, err := uc.plans.GetByID(txCtx, ownerID, deletedEvent.PlanID)
		if err != nil {
			return err
		}
		if plan == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		if uc.media != nil && deletedEvent.DeletedAt != nil {
			deletedMedia, err := uc.media.ListByEvent(txCtx, ownerID, id, true)
			if err != nil {
				return err
			}
			for _, item := range deletedMedia {
				if item == nil || item.DeletedAt == nil || !item.DeletedAt.Equal(*deletedEvent.DeletedAt) {
					continue
				}
				if _, err := uc.media.Restore(txCtx, ownerID, item.ID); err != nil {
					return err
				}
				if err := uc.resumePausedMediaJobs(txCtx, ownerID, item.ID, time.Now().UTC()); err != nil {
					return err
				}
			}
		}
		restored, err := uc.events.Restore(txCtx, ownerID, id)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := uc.plans.Touch(txCtx, ownerID, deletedEvent.PlanID, now); err != nil {
			return err
		}
		data = &v1.RestoreEventReply_Data{Event: toEventInfo(restored)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (uc *EventUsecase) PermanentlyDeleteEvent(ctx context.Context, id int32) (*v1.PermanentlyDeleteEventReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	var data *v1.PermanentlyDeleteEventReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		active, err := getEventByIDForUpdate(txCtx, uc.events, ownerID, id)
		if err != nil {
			return err
		}
		if active != nil {
			return httpErrors.E(httpErrors.ErrConflict)
		}
		deletedEvent, err := getDeletedEventByIDForUpdate(txCtx, uc.events, ownerID, id)
		if err != nil {
			return err
		}
		if deletedEvent == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		if uc.media != nil {
			count, err := uc.media.CountByEvent(txCtx, ownerID, id, true)
			if err != nil {
				return err
			}
			if count > 0 {
				return httpErrors.E(httpErrors.ErrConflict)
			}
		}
		deletedAt := time.Now().UTC()
		if err := uc.events.PermanentlyDelete(txCtx, ownerID, id); err != nil {
			return err
		}
		if err := uc.plans.Touch(txCtx, ownerID, deletedEvent.PlanID, deletedAt); err != nil {
			return err
		}
		data = &v1.PermanentlyDeleteEventReply_Data{Id: id}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func toEventInfo(event *Event) *v1.EventInfo {
	if event == nil {
		return nil
	}
	return &v1.EventInfo{
		CoverMediaId: event.CoverMediaID,
		Id:           event.ID,
		PlanId:       event.PlanID,
		Name:         event.Name,
		EventDate:    formatEventDate(event.EventDate),
		Location:     event.Location,
		NoteJson:     event.NoteJSON,
		CreatedAt:    formatTime(event.CreatedAt),
		UpdatedAt:    formatTime(event.UpdatedAt),
	}
}

func formatEventDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.UTC).Format("2006-01-02")
}

func toDeletedEventInfo(event *Event) *v1.DeletedEventInfo {
	if event == nil {
		return nil
	}
	var deletedAt string
	var purgeAt string
	if event.DeletedAt != nil && !event.DeletedAt.IsZero() {
		deletedAt = formatTime(*event.DeletedAt)
		purgeAt = formatTime(event.DeletedAt.Add(30 * 24 * time.Hour))
	}
	return &v1.DeletedEventInfo{
		Id:        event.ID,
		PlanId:    event.PlanID,
		Name:      event.Name,
		EventDate: formatEventDate(event.EventDate),
		Location:  event.Location,
		NoteJson:  event.NoteJSON,
		CreatedAt: formatTime(event.CreatedAt),
		UpdatedAt: formatTime(event.UpdatedAt),
		DeletedAt: deletedAt,
		PurgeAt:   purgeAt,
	}
}
