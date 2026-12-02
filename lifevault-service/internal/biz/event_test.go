package biz

import (
	"context"
	"io"
	"testing"
	"time"

	"lifevault-service/internal/auth"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
)

type eventRepoBizFake struct {
	createFn          func(context.Context, int32, *Event) (*Event, error)
	getFn             func(context.Context, int32, int32) (*Event, error)
	getDeletedFn      func(context.Context, int32, int32) (*Event, error)
	listFn            func(context.Context, int32, int32) ([]*Event, error)
	listDeletedFn     func(context.Context, int32) ([]*Event, error)
	countDeletedFn    func(context.Context, int32) (int64, error)
	updateFn          func(context.Context, int32, *Event) (*Event, error)
	moveFn            func(context.Context, int32, int32, int32) (*Event, error)
	softDeleteFn      func(context.Context, int32, int32, time.Time) error
	restoreFn         func(context.Context, int32, int32) (*Event, error)
	permanentDeleteFn func(context.Context, int32, int32) error
	countByPlanFn     func(context.Context, int32, int32, bool) (int64, error)
}

func (r eventRepoBizFake) Create(ctx context.Context, ownerID int32, event *Event) (*Event, error) {
	if r.createFn != nil {
		return r.createFn(ctx, ownerID, event)
	}
	return nil, nil
}

func (r eventRepoBizFake) GetByID(ctx context.Context, ownerID int32, id int32) (*Event, error) {
	if r.getFn != nil {
		return r.getFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r eventRepoBizFake) GetDeletedByID(ctx context.Context, ownerID int32, id int32) (*Event, error) {
	if r.getDeletedFn != nil {
		return r.getDeletedFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r eventRepoBizFake) ListByPlan(ctx context.Context, ownerID int32, planID int32) ([]*Event, error) {
	if r.listFn != nil {
		return r.listFn(ctx, ownerID, planID)
	}
	return nil, nil
}

func (r eventRepoBizFake) ListDeleted(ctx context.Context, ownerID int32) ([]*Event, error) {
	if r.listDeletedFn != nil {
		return r.listDeletedFn(ctx, ownerID)
	}
	return nil, nil
}

func (r eventRepoBizFake) CountDeleted(ctx context.Context, ownerID int32) (int64, error) {
	if r.countDeletedFn != nil {
		return r.countDeletedFn(ctx, ownerID)
	}
	return 0, nil
}

func (r eventRepoBizFake) Update(ctx context.Context, ownerID int32, event *Event) (*Event, error) {
	if r.updateFn != nil {
		return r.updateFn(ctx, ownerID, event)
	}
	return nil, nil
}

func (r eventRepoBizFake) Move(ctx context.Context, ownerID int32, id int32, targetPlanID int32) (*Event, error) {
	if r.moveFn != nil {
		return r.moveFn(ctx, ownerID, id, targetPlanID)
	}
	return nil, nil
}

func (r eventRepoBizFake) SoftDelete(ctx context.Context, ownerID int32, id int32, deletedAt time.Time) error {
	if r.softDeleteFn != nil {
		return r.softDeleteFn(ctx, ownerID, id, deletedAt)
	}
	return nil
}

func (r eventRepoBizFake) Restore(ctx context.Context, ownerID int32, id int32) (*Event, error) {
	if r.restoreFn != nil {
		return r.restoreFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r eventRepoBizFake) PermanentlyDelete(ctx context.Context, ownerID int32, id int32) error {
	if r.permanentDeleteFn != nil {
		return r.permanentDeleteFn(ctx, ownerID, id)
	}
	return nil
}

func (r eventRepoBizFake) CountByPlan(ctx context.Context, ownerID int32, planID int32, includeDeleted bool) (int64, error) {
	if r.countByPlanFn != nil {
		return r.countByPlanFn(ctx, ownerID, planID, includeDeleted)
	}
	return 0, nil
}

type eventPlanRepoBizFake struct {
	createFn func(context.Context, int32, *Plan) (*Plan, error)
	getFn    func(context.Context, int32, int32) (*Plan, error)
	listFn   func(context.Context, int32) ([]*Plan, error)
	updateFn func(context.Context, int32, *Plan) (*Plan, error)
	touchFn  func(context.Context, int32, int32, time.Time) error
	deleteFn func(context.Context, int32, int32) error
	countFn  func(context.Context, int32, int32, bool) (int64, error)
}

func (r eventPlanRepoBizFake) Create(ctx context.Context, ownerID int32, plan *Plan) (*Plan, error) {
	if r.createFn != nil {
		return r.createFn(ctx, ownerID, plan)
	}
	return nil, nil
}

func (r eventPlanRepoBizFake) GetByID(ctx context.Context, ownerID int32, id int32) (*Plan, error) {
	if r.getFn != nil {
		return r.getFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r eventPlanRepoBizFake) List(ctx context.Context, ownerID int32) ([]*Plan, error) {
	if r.listFn != nil {
		return r.listFn(ctx, ownerID)
	}
	return nil, nil
}

func (r eventPlanRepoBizFake) Count(context.Context, int32) (int64, error) { return 0, nil }

func (r eventPlanRepoBizFake) Update(ctx context.Context, ownerID int32, plan *Plan) (*Plan, error) {
	if r.updateFn != nil {
		return r.updateFn(ctx, ownerID, plan)
	}
	return nil, nil
}

func (r eventPlanRepoBizFake) Touch(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
	if r.touchFn != nil {
		return r.touchFn(ctx, ownerID, id, touchedAt)
	}
	return nil
}

func (r eventPlanRepoBizFake) Delete(ctx context.Context, ownerID int32, id int32) error {
	if r.deleteFn != nil {
		return r.deleteFn(ctx, ownerID, id)
	}
	return nil
}

func (r eventPlanRepoBizFake) CountEvents(ctx context.Context, ownerID int32, id int32, includeDeleted bool) (int64, error) {
	if r.countFn != nil {
		return r.countFn(ctx, ownerID, id, includeDeleted)
	}
	return 0, nil
}

type eventTxMarker struct{}

type eventTxFake struct{}

func (eventTxFake) ExecTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(context.WithValue(ctx, eventTxMarker{}, true))
}

func newEventUsecaseForTest(events eventRepoBizFake, plans eventPlanRepoBizFake) *EventUsecase {
	return NewEventUsecase(events, plans, eventTxFake{}, log.NewStdLogger(io.Discard))
}

type eventMediaGuardFake struct {
	MediaRepo
	count             int64
	listByEventFn     func(context.Context, int32, int32, bool) ([]*Media, error)
	softDeleteBatchFn func(context.Context, int32, []int32, time.Time, time.Time) ([]*Media, error)
	restoreFn         func(context.Context, int32, int32) (*Media, error)
}

func (f eventMediaGuardFake) CountByEvent(context.Context, int32, int32, bool) (int64, error) {
	return f.count, nil
}

func (f eventMediaGuardFake) ListByEvent(ctx context.Context, ownerID int32, eventID int32, includeDeleted bool) ([]*Media, error) {
	if f.listByEventFn != nil {
		return f.listByEventFn(ctx, ownerID, eventID, includeDeleted)
	}
	return nil, nil
}

func (f eventMediaGuardFake) SoftDeleteBatch(ctx context.Context, ownerID int32, ids []int32, deletedAt time.Time, purgeAt time.Time) ([]*Media, error) {
	if f.softDeleteBatchFn != nil {
		return f.softDeleteBatchFn(ctx, ownerID, ids, deletedAt, purgeAt)
	}
	return nil, nil
}

func (f eventMediaGuardFake) Restore(ctx context.Context, ownerID int32, id int32) (*Media, error) {
	if f.restoreFn != nil {
		return f.restoreFn(ctx, ownerID, id)
	}
	return nil, nil
}

func TestEventUsecaseCreateEventFailsWhenPlanNotOwned(t *testing.T) {
	uc := newEventUsecaseForTest(eventRepoBizFake{}, eventPlanRepoBizFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*Plan, error) {
			if ownerID != 7 || id != 3 {
				t.Fatalf("unexpected owner/plan: %d %d", ownerID, id)
			}
			return nil, nil
		},
	})

	data, err := uc.CreateEvent(auth.WithAccountID(context.Background(), 7), &Event{
		PlanID:    3,
		Name:      "Huangshan",
		EventDate: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
	})

	if data != nil {
		t.Fatalf("expected nil data, got %+v", data)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrNotFound.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventUsecaseMoveEventFailsWhenTargetPlanNotOwned(t *testing.T) {
	uc := newEventUsecaseForTest(eventRepoBizFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
			return &Event{ID: id, OwnerID: ownerID, PlanID: 3, Name: "Huangshan"}, nil
		},
	}, eventPlanRepoBizFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*Plan, error) {
			if id == 3 {
				return &Plan{ID: 3, OwnerID: ownerID, Name: "Source"}, nil
			}
			return nil, nil
		},
	})

	data, err := uc.MoveEvent(auth.WithAccountID(context.Background(), 7), 9, 4)

	if data != nil {
		t.Fatalf("expected nil data, got %+v", data)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrNotFound.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventUsecaseMoveEventTouchesSourceAndTargetPlansInOneTransaction(t *testing.T) {
	touched := make([]int32, 0, 2)
	uc := newEventUsecaseForTest(eventRepoBizFake{
		getFn: func(ctx context.Context, ownerID int32, id int32) (*Event, error) {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in get")
			}
			return &Event{ID: id, OwnerID: ownerID, PlanID: 3, Name: "Huangshan"}, nil
		},
		moveFn: func(ctx context.Context, ownerID int32, id int32, targetPlanID int32) (*Event, error) {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in move")
			}
			return &Event{
				ID:        id,
				OwnerID:   ownerID,
				PlanID:    targetPlanID,
				Name:      "Huangshan",
				EventDate: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
			}, nil
		},
	}, eventPlanRepoBizFake{
		getFn: func(ctx context.Context, ownerID int32, id int32) (*Plan, error) {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in plan lookup")
			}
			return &Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
		touchFn: func(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in touch")
			}
			if touchedAt.IsZero() {
				t.Fatal("expected touch timestamp")
			}
			touched = append(touched, id)
			return nil
		},
	})

	data, err := uc.MoveEvent(auth.WithAccountID(context.Background(), 7), 9, 4)

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || data.Event == nil || data.Event.PlanId != 4 {
		t.Fatalf("unexpected data: %+v", data)
	}
	if len(touched) != 2 || touched[0] != 3 || touched[1] != 4 {
		t.Fatalf("unexpected touched plans: %+v", touched)
	}
}

func TestEventUsecaseUpdateEventTouchesOwningPlan(t *testing.T) {
	touched := int32(0)
	uc := newEventUsecaseForTest(eventRepoBizFake{
		getFn: func(ctx context.Context, ownerID int32, id int32) (*Event, error) {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in get")
			}
			return &Event{
				ID:        id,
				OwnerID:   ownerID,
				PlanID:    3,
				Name:      "Old",
				EventDate: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
			}, nil
		},
		updateFn: func(ctx context.Context, ownerID int32, event *Event) (*Event, error) {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in update")
			}
			return &Event{
				ID:        event.ID,
				OwnerID:   ownerID,
				PlanID:    event.PlanID,
				Name:      event.Name,
				EventDate: event.EventDate,
				Location:  event.Location,
				NoteJSON:  event.NoteJSON,
			}, nil
		},
	}, eventPlanRepoBizFake{
		getFn: func(ctx context.Context, ownerID int32, id int32) (*Plan, error) {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in plan lookup")
			}
			return &Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
		touchFn: func(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in touch")
			}
			touched = id
			return nil
		},
	})

	data, err := uc.UpdateEvent(auth.WithAccountID(context.Background(), 7), &Event{
		ID:        9,
		Name:      "New",
		EventDate: time.Date(2026, time.September, 2, 0, 0, 0, 0, time.UTC),
		Location:  "Anhui",
		NoteJSON:  `{"type":"doc","content":[]}`,
	})

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || data.Event == nil || data.Event.Name != "New" {
		t.Fatalf("unexpected data: %+v", data)
	}
	if touched != 3 {
		t.Fatalf("unexpected touched plan: %d", touched)
	}
}

func TestEventUsecaseListEventsKeepsRepositoryOrder(t *testing.T) {
	now := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)
	uc := newEventUsecaseForTest(eventRepoBizFake{
		listFn: func(_ context.Context, ownerID int32, planID int32) ([]*Event, error) {
			if ownerID != 7 || planID != 3 {
				t.Fatalf("unexpected owner/plan: %d %d", ownerID, planID)
			}
			return []*Event{
				{ID: 2, OwnerID: ownerID, PlanID: planID, Name: "Second", EventDate: now},
				{ID: 1, OwnerID: ownerID, PlanID: planID, Name: "First", EventDate: now.AddDate(0, 0, -1)},
			}, nil
		},
	}, eventPlanRepoBizFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*Plan, error) {
			return &Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
	})

	data, err := uc.ListEvents(auth.WithAccountID(context.Background(), 7), 3)

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || len(data.Items) != 2 {
		t.Fatalf("unexpected data: %+v", data)
	}
	if data.Items[0].Id != 2 || data.Items[1].Id != 1 {
		t.Fatalf("repository order changed: %+v", data.Items)
	}
}

func TestEventUsecaseDeleteEventSetsDeletedAtAndTouchesPlan(t *testing.T) {
	deletedAtSeen := time.Time{}
	touchedPlanID := int32(0)
	uc := newEventUsecaseForTest(eventRepoBizFake{
		getFn: func(ctx context.Context, ownerID int32, id int32) (*Event, error) {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in get")
			}
			return &Event{
				ID:        id,
				OwnerID:   ownerID,
				PlanID:    3,
				Name:      "Huangshan",
				EventDate: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
			}, nil
		},
		softDeleteFn: func(ctx context.Context, ownerID int32, id int32, deletedAt time.Time) error {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in delete")
			}
			deletedAtSeen = deletedAt
			return nil
		},
	}, eventPlanRepoBizFake{
		touchFn: func(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in touch")
			}
			touchedPlanID = id
			return nil
		},
	})

	data, err := uc.DeleteEvent(auth.WithAccountID(context.Background(), 7), 9)

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || data.Event == nil || data.Event.Id != 9 {
		t.Fatalf("unexpected data: %+v", data)
	}
	if deletedAtSeen.IsZero() {
		t.Fatal("expected deleted_at to be set")
	}
	if data.Event.DeletedAt == "" || data.Event.PurgeAt == "" {
		t.Fatalf("expected deleted timestamps, got %+v", data.Event)
	}
	if touchedPlanID != 3 {
		t.Fatalf("unexpected touched plan: %d", touchedPlanID)
	}
}

func TestEventUsecaseDeleteEventMovesActiveMediaToRecycleBin(t *testing.T) {
	var deletedMediaIDs []int32
	var mediaDeletedAt time.Time
	var mediaPurgeAt time.Time
	uc := NewEventUsecaseWithMedia(eventRepoBizFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
			return &Event{ID: id, OwnerID: ownerID, PlanID: 3, Name: "Huangshan"}, nil
		},
	}, eventPlanRepoBizFake{}, eventTxFake{}, eventMediaGuardFake{
		listByEventFn: func(_ context.Context, ownerID int32, eventID int32, includeDeleted bool) ([]*Media, error) {
			if ownerID != 7 || eventID != 9 || includeDeleted {
				t.Fatalf("unexpected media list scope: owner=%d event=%d includeDeleted=%v", ownerID, eventID, includeDeleted)
			}
			return []*Media{{ID: 41}, {ID: 42}}, nil
		},
		softDeleteBatchFn: func(_ context.Context, ownerID int32, ids []int32, deletedAt time.Time, purgeAt time.Time) ([]*Media, error) {
			if ownerID != 7 {
				t.Fatalf("unexpected media owner: %d", ownerID)
			}
			deletedMediaIDs = append([]int32(nil), ids...)
			mediaDeletedAt = deletedAt
			mediaPurgeAt = purgeAt
			return []*Media{{ID: 41}, {ID: 42}}, nil
		},
	}, log.NewStdLogger(io.Discard))

	_, err := uc.DeleteEvent(auth.WithAccountID(context.Background(), 7), 9)
	if err != nil {
		t.Fatalf("delete event: %v", err)
	}
	if len(deletedMediaIDs) != 2 || deletedMediaIDs[0] != 41 || deletedMediaIDs[1] != 42 {
		t.Fatalf("unexpected media ids: %+v", deletedMediaIDs)
	}
	if mediaDeletedAt.IsZero() || !mediaPurgeAt.Equal(mediaDeletedAt.Add(30*24*time.Hour)) {
		t.Fatalf("unexpected media recycle timestamps: deleted=%v purge=%v", mediaDeletedAt, mediaPurgeAt)
	}
}

func TestEventUsecaseRestoreEventRestoresMediaDeletedWithEvent(t *testing.T) {
	deletedAt := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	var restoredMediaIDs []int32
	jobs := &mediaJobRepoFake{}
	uc := NewEventUsecaseWithMediaAndJobs(eventRepoBizFake{
		getDeletedFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
			return &Event{ID: id, OwnerID: ownerID, PlanID: 3, Name: "Huangshan", DeletedAt: &deletedAt}, nil
		},
		restoreFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
			return &Event{ID: id, OwnerID: ownerID, PlanID: 3, Name: "Huangshan"}, nil
		},
	}, eventPlanRepoBizFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*Plan, error) {
			return &Plan{ID: id, OwnerID: ownerID}, nil
		},
	}, eventTxFake{}, eventMediaGuardFake{
		listByEventFn: func(_ context.Context, ownerID int32, eventID int32, includeDeleted bool) ([]*Media, error) {
			if ownerID != 7 || eventID != 9 || !includeDeleted {
				t.Fatalf("unexpected deleted media list scope: owner=%d event=%d includeDeleted=%v", ownerID, eventID, includeDeleted)
			}
			otherDeletedAt := deletedAt.Add(time.Minute)
			return []*Media{
				{ID: 41, DeletedAt: &deletedAt},
				{ID: 42, DeletedAt: &otherDeletedAt},
			}, nil
		},
		restoreFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
			if ownerID != 7 {
				t.Fatalf("unexpected media restore owner: %d", ownerID)
			}
			restoredMediaIDs = append(restoredMediaIDs, id)
			return &Media{ID: id}, nil
		},
	}, jobs, log.NewStdLogger(io.Discard))

	_, err := uc.RestoreEvent(auth.WithAccountID(context.Background(), 7), 9)
	if err != nil {
		t.Fatalf("restore event: %v", err)
	}
	if len(restoredMediaIDs) != 1 || restoredMediaIDs[0] != 41 {
		t.Fatalf("unexpected restored media ids: %+v", restoredMediaIDs)
	}
	if len(jobs.resumed) != 1 || jobs.resumed[0] != 41 {
		t.Fatalf("unexpected resumed media jobs: %+v", jobs.resumed)
	}
}

func TestEventUsecaseRestoreEventClearsDeletedAtAndKeepsOriginalPlanID(t *testing.T) {
	touchedPlanID := int32(0)
	uc := newEventUsecaseForTest(eventRepoBizFake{
		getDeletedFn: func(ctx context.Context, ownerID int32, id int32) (*Event, error) {
			deletedAt := time.Date(2026, time.September, 1, 12, 0, 0, 0, time.UTC)
			return &Event{
				ID:        id,
				OwnerID:   ownerID,
				PlanID:    3,
				Name:      "Huangshan",
				EventDate: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
				DeletedAt: &deletedAt,
			}, nil
		},
		restoreFn: func(ctx context.Context, ownerID int32, id int32) (*Event, error) {
			if ctx.Value(eventTxMarker{}) != true {
				t.Fatal("expected transactional context in restore")
			}
			return &Event{
				ID:        id,
				OwnerID:   ownerID,
				PlanID:    3,
				Name:      "Huangshan",
				EventDate: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
			}, nil
		},
	}, eventPlanRepoBizFake{
		getFn: func(ctx context.Context, ownerID int32, id int32) (*Plan, error) {
			return &Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
		touchFn: func(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
			touchedPlanID = id
			return nil
		},
	})

	data, err := uc.RestoreEvent(auth.WithAccountID(context.Background(), 7), 9)

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || data.Event == nil || data.Event.PlanId != 3 {
		t.Fatalf("unexpected data: %+v", data)
	}
	if touchedPlanID != 3 {
		t.Fatalf("unexpected touched plan: %d", touchedPlanID)
	}
}

func TestEventUsecaseRestoreEventFailsWhenOriginalPlanMissing(t *testing.T) {
	uc := newEventUsecaseForTest(eventRepoBizFake{
		getDeletedFn: func(ctx context.Context, ownerID int32, id int32) (*Event, error) {
			deletedAt := time.Date(2026, time.September, 1, 12, 0, 0, 0, time.UTC)
			return &Event{
				ID:        id,
				OwnerID:   ownerID,
				PlanID:    3,
				Name:      "Huangshan",
				EventDate: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
				DeletedAt: &deletedAt,
			}, nil
		},
	}, eventPlanRepoBizFake{
		getFn: func(context.Context, int32, int32) (*Plan, error) {
			return nil, nil
		},
	})

	data, err := uc.RestoreEvent(auth.WithAccountID(context.Background(), 7), 9)

	if data != nil {
		t.Fatalf("expected nil data, got %+v", data)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrNotFound.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventUsecasePermanentlyDeleteEventRejectsActiveEvent(t *testing.T) {
	uc := newEventUsecaseForTest(eventRepoBizFake{
		getFn: func(context.Context, int32, int32) (*Event, error) {
			return &Event{ID: 9, OwnerID: 7, PlanID: 3, Name: "Active"}, nil
		},
	}, eventPlanRepoBizFake{})

	data, err := uc.PermanentlyDeleteEvent(auth.WithAccountID(context.Background(), 7), 9)

	if data != nil {
		t.Fatalf("expected nil data, got %+v", data)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrConflict.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventUsecasePermanentlyDeleteEventRunsInsideTransactionAndTouchesPlan(t *testing.T) {
	var touchedPlanID int32
	var touchSawTx bool
	uc := newEventUsecaseForTest(eventRepoBizFake{
		getDeletedFn: func(ctx context.Context, ownerID int32, id int32) (*Event, error) {
			if _, ok := ctx.Value(eventTxMarker{}).(bool); !ok {
				t.Fatal("expected deleted lookup to run inside transaction")
			}
			return &Event{ID: id, OwnerID: ownerID, PlanID: 3, Name: "Deleted", DeletedAt: timePtr(time.Now().UTC())}, nil
		},
		permanentDeleteFn: func(ctx context.Context, ownerID int32, id int32) error {
			if _, ok := ctx.Value(eventTxMarker{}).(bool); !ok {
				t.Fatal("expected permanent delete to run inside transaction")
			}
			return nil
		},
	}, eventPlanRepoBizFake{
		touchFn: func(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
			_, touchSawTx = ctx.Value(eventTxMarker{}).(bool)
			touchedPlanID = id
			if ownerID != 7 {
				t.Fatalf("unexpected ownerID: %d", ownerID)
			}
			if touchedAt.IsZero() {
				t.Fatal("expected non-zero touchedAt")
			}
			return nil
		},
	})

	data, err := uc.PermanentlyDeleteEvent(auth.WithAccountID(context.Background(), 7), 9)

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || data.Id != 9 {
		t.Fatalf("unexpected data: %+v", data)
	}
	if !touchSawTx {
		t.Fatal("expected plan touch to run inside transaction")
	}
	if touchedPlanID != 3 {
		t.Fatalf("unexpected touched plan id: %d", touchedPlanID)
	}
}

func TestEventUsecasePermanentlyDeleteEventRejectsEventWithAnyMedia(t *testing.T) {
	deleted := &Event{ID: 9, OwnerID: 7, PlanID: 3, DeletedAt: timePtr(time.Now().UTC())}
	deletedCalled := false
	uc := NewEventUsecaseWithMedia(eventRepoBizFake{
		getDeletedFn:      func(context.Context, int32, int32) (*Event, error) { return deleted, nil },
		permanentDeleteFn: func(context.Context, int32, int32) error { deletedCalled = true; return nil },
	}, eventPlanRepoBizFake{}, eventTxFake{}, eventMediaGuardFake{count: 1}, log.NewStdLogger(io.Discard))
	_, err := uc.PermanentlyDeleteEvent(auth.WithAccountID(context.Background(), 7), 9)
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrConflict.Code {
		t.Fatalf("error = %v, want conflict", err)
	}
	if deletedCalled {
		t.Fatal("event permanently deleted while media still exists")
	}
}

func TestEventUsecaseListDeletedEventsSetsPurgeAtThirtyDaysLater(t *testing.T) {
	deletedAt := time.Date(2026, time.September, 1, 12, 0, 0, 0, time.UTC)
	uc := newEventUsecaseForTest(eventRepoBizFake{
		listDeletedFn: func(context.Context, int32) ([]*Event, error) {
			return []*Event{{
				ID:        9,
				OwnerID:   7,
				PlanID:    3,
				Name:      "Deleted",
				EventDate: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
				DeletedAt: &deletedAt,
			}}, nil
		},
	}, eventPlanRepoBizFake{})

	data, err := uc.ListDeletedEvents(auth.WithAccountID(context.Background(), 7))

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || len(data.Items) != 1 {
		t.Fatalf("unexpected data: %+v", data)
	}
	want := formatTime(deletedAt.Add(30 * 24 * time.Hour))
	if data.Items[0].PurgeAt != want {
		t.Fatalf("purge_at: got %q want %q", data.Items[0].PurgeAt, want)
	}
}

func timePtr(value time.Time) *time.Time {
	return &value
}

func (r eventRepoBizFake) SetCover(context.Context, int32, int32, int32) (*Event, error) {
	return nil, nil
}
