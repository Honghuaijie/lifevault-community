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

type planRepoBizFake struct {
	createFn      func(context.Context, int32, *Plan) (*Plan, error)
	getFn         func(context.Context, int32, int32) (*Plan, error)
	listFn        func(context.Context, int32) ([]*Plan, error)
	countFn       func(context.Context, int32) (int64, error)
	updateFn      func(context.Context, int32, *Plan) (*Plan, error)
	touchFn       func(context.Context, int32, int32, time.Time) error
	deleteFn      func(context.Context, int32, int32) error
	countEventsFn func(context.Context, int32, int32, bool) (int64, error)
}

func (r planRepoBizFake) Create(ctx context.Context, ownerID int32, plan *Plan) (*Plan, error) {
	if r.createFn != nil {
		return r.createFn(ctx, ownerID, plan)
	}
	return nil, nil
}

func (r planRepoBizFake) GetByID(ctx context.Context, ownerID int32, id int32) (*Plan, error) {
	if r.getFn != nil {
		return r.getFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r planRepoBizFake) List(ctx context.Context, ownerID int32) ([]*Plan, error) {
	if r.listFn != nil {
		return r.listFn(ctx, ownerID)
	}
	return nil, nil
}

func (r planRepoBizFake) Count(ctx context.Context, ownerID int32) (int64, error) {
	if r.countFn != nil {
		return r.countFn(ctx, ownerID)
	}
	return 0, nil
}

func (r planRepoBizFake) Update(ctx context.Context, ownerID int32, plan *Plan) (*Plan, error) {
	if r.updateFn != nil {
		return r.updateFn(ctx, ownerID, plan)
	}
	return nil, nil
}

func (r planRepoBizFake) Touch(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
	if r.touchFn != nil {
		return r.touchFn(ctx, ownerID, id, touchedAt)
	}
	return nil
}

func (r planRepoBizFake) Delete(ctx context.Context, ownerID int32, id int32) error {
	if r.deleteFn != nil {
		return r.deleteFn(ctx, ownerID, id)
	}
	return nil
}

func (r planRepoBizFake) CountEvents(ctx context.Context, ownerID int32, id int32, includeDeleted bool) (int64, error) {
	if r.countEventsFn != nil {
		return r.countEventsFn(ctx, ownerID, id, includeDeleted)
	}
	return 0, nil
}

func newPlanUsecaseForTest(repo planRepoBizFake) *PlanUsecase {
	return NewPlanUsecase(repo, log.NewStdLogger(io.Discard))
}

func TestPlanUsecaseGetPlanUsesContextAccountID(t *testing.T) {
	now := time.Now().UTC()
	uc := newPlanUsecaseForTest(planRepoBizFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*Plan, error) {
			if ownerID != 7 {
				t.Fatalf("ownerID: got %d want 7", ownerID)
			}
			if id != 5 {
				t.Fatalf("id: got %d want 5", id)
			}
			return &Plan{
				ID:          5,
				OwnerID:     7,
				Name:        "Huangshan",
				Description: "trip",
				CreatedAt:   now,
				UpdatedAt:   now,
			}, nil
		},
	})

	data, err := uc.GetPlan(auth.WithAccountID(context.Background(), 7), 5)

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || data.Plan == nil || data.Plan.Id != 5 {
		t.Fatalf("unexpected data: %+v", data)
	}
}

func TestPlanUsecaseUpdatePlanReturnsNotFoundWhenPlanBelongsToAnotherAccount(t *testing.T) {
	uc := newPlanUsecaseForTest(planRepoBizFake{
		updateFn: func(_ context.Context, ownerID int32, plan *Plan) (*Plan, error) {
			if ownerID != 7 {
				t.Fatalf("ownerID: got %d want 7", ownerID)
			}
			return nil, httpErrors.E(httpErrors.ErrNotFound)
		},
	})

	data, err := uc.UpdatePlan(auth.WithAccountID(context.Background(), 7), &Plan{
		ID:          9,
		Name:        "Trip",
		Description: "desc",
	})

	if data != nil {
		t.Fatalf("expected nil data, got %+v", data)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrNotFound.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPlanUsecaseListPlansKeepsRepositoryOrder(t *testing.T) {
	now := time.Now().UTC()
	plans := []*Plan{
		{ID: 2, OwnerID: 7, Name: "Second", UpdatedAt: now, CreatedAt: now},
		{ID: 1, OwnerID: 7, Name: "First", UpdatedAt: now.Add(-time.Minute), CreatedAt: now.Add(-time.Minute)},
	}
	uc := newPlanUsecaseForTest(planRepoBizFake{
		listFn: func(_ context.Context, ownerID int32) ([]*Plan, error) {
			if ownerID != 7 {
				t.Fatalf("ownerID: got %d want 7", ownerID)
			}
			return plans, nil
		},
		countFn: func(_ context.Context, ownerID int32) (int64, error) {
			if ownerID != 7 {
				t.Fatalf("ownerID: got %d want 7", ownerID)
			}
			return 51, nil
		},
	})

	data, err := uc.ListPlans(auth.WithAccountID(context.Background(), 7))

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || len(data.Items) != 2 {
		t.Fatalf("unexpected data: %+v", data)
	}
	if data.Items[0].Id != 2 || data.Items[1].Id != 1 {
		t.Fatalf("repository order changed: %+v", data.Items)
	}
	if data.Total != 51 {
		t.Fatalf("total: got %d want 51", data.Total)
	}
}

func TestPlanUsecaseDeletePlanRejectsActiveEvent(t *testing.T) {
	uc := newPlanUsecaseForTest(planRepoBizFake{
		deleteFn: func(_ context.Context, ownerID int32, id int32) error {
			if ownerID != 7 || id != 3 {
				t.Fatalf("unexpected args: owner=%d id=%d", ownerID, id)
			}
			return httpErrors.E(httpErrors.ErrPlanNotEmpty)
		},
	})

	data, err := uc.DeletePlan(auth.WithAccountID(context.Background(), 7), 3)

	if data != nil {
		t.Fatalf("expected nil data, got %+v", data)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrPlanNotEmpty.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPlanUsecaseDeletePlanRejectsSoftDeletedEvent(t *testing.T) {
	uc := newPlanUsecaseForTest(planRepoBizFake{
		deleteFn: func(_ context.Context, ownerID int32, id int32) error {
			return httpErrors.E(httpErrors.ErrPlanNotEmpty)
		},
	})

	data, err := uc.DeletePlan(auth.WithAccountID(context.Background(), 7), 3)

	if data != nil {
		t.Fatalf("expected nil data, got %+v", data)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrPlanNotEmpty.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPlanUsecaseDeletePlanSucceedsWhenAllScopeEventCountIsZero(t *testing.T) {
	deleted := int32(0)
	uc := newPlanUsecaseForTest(planRepoBizFake{
		deleteFn: func(_ context.Context, ownerID int32, id int32) error {
			deleted = id
			return nil
		},
	})

	data, err := uc.DeletePlan(auth.WithAccountID(context.Background(), 7), 3)

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if data == nil || data.Id != 3 {
		t.Fatalf("unexpected data: %+v", data)
	}
	if deleted != 3 {
		t.Fatalf("unexpected deleted plan id: %d", deleted)
	}
}
