package service

import (
	"context"
	"io"
	"testing"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
)

type planRepoFake struct {
	createFn      func(context.Context, int32, *biz.Plan) (*biz.Plan, error)
	getFn         func(context.Context, int32, int32) (*biz.Plan, error)
	listFn        func(context.Context, int32) ([]*biz.Plan, error)
	countFn       func(context.Context, int32) (int64, error)
	updateFn      func(context.Context, int32, *biz.Plan) (*biz.Plan, error)
	touchFn       func(context.Context, int32, int32, time.Time) error
	deleteFn      func(context.Context, int32, int32) error
	countEventsFn func(context.Context, int32, int32, bool) (int64, error)
}

func (r planRepoFake) Count(ctx context.Context, ownerID int32) (int64, error) {
	if r.countFn != nil {
		return r.countFn(ctx, ownerID)
	}
	return 0, nil
}

func (r planRepoFake) Create(ctx context.Context, ownerID int32, plan *biz.Plan) (*biz.Plan, error) {
	if r.createFn != nil {
		return r.createFn(ctx, ownerID, plan)
	}
	return nil, nil
}

func (r planRepoFake) GetByID(ctx context.Context, ownerID int32, id int32) (*biz.Plan, error) {
	if r.getFn != nil {
		return r.getFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r planRepoFake) List(ctx context.Context, ownerID int32) ([]*biz.Plan, error) {
	if r.listFn != nil {
		return r.listFn(ctx, ownerID)
	}
	return nil, nil
}

func (r planRepoFake) Update(ctx context.Context, ownerID int32, plan *biz.Plan) (*biz.Plan, error) {
	if r.updateFn != nil {
		return r.updateFn(ctx, ownerID, plan)
	}
	return nil, nil
}

func (r planRepoFake) Touch(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
	if r.touchFn != nil {
		return r.touchFn(ctx, ownerID, id, touchedAt)
	}
	return nil
}

func (r planRepoFake) Delete(ctx context.Context, ownerID int32, id int32) error {
	if r.deleteFn != nil {
		return r.deleteFn(ctx, ownerID, id)
	}
	return nil
}

func (r planRepoFake) CountEvents(ctx context.Context, ownerID int32, id int32, includeDeleted bool) (int64, error) {
	if r.countEventsFn != nil {
		return r.countEventsFn(ctx, ownerID, id, includeDeleted)
	}
	return 0, nil
}

func newTestPlanService(repo planRepoFake) *PlanService {
	logger := log.NewStdLogger(io.Discard)
	return NewPlanService(biz.NewPlanUsecase(repo, logger))
}

func TestPlanServiceCreatePlanRejectsNilBody(t *testing.T) {
	svc := newTestPlanService(planRepoFake{})

	reply, err := svc.CreatePlan(auth.WithAccountID(context.Background(), 7), nil)

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidRequestBody.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPlanServiceCreatePlanValidatesTrimmedNameLength(t *testing.T) {
	svc := newTestPlanService(planRepoFake{})

	reply, err := svc.CreatePlan(auth.WithAccountID(context.Background(), 7), &v1.CreatePlanRequest{
		Name:        "   ",
		Description: "desc",
	})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrMissingRequiredField.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPlanServiceGetPlanRejectsInvalidID(t *testing.T) {
	svc := newTestPlanService(planRepoFake{})

	reply, err := svc.GetPlan(auth.WithAccountID(context.Background(), 7), &v1.GetPlanRequest{Id: 0})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidID.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPlanServiceUpdatePlanRejectsDescriptionTooLong(t *testing.T) {
	svc := newTestPlanService(planRepoFake{})

	reply, err := svc.UpdatePlan(auth.WithAccountID(context.Background(), 7), &v1.UpdatePlanRequest{
		Id:          1,
		Name:        "trip",
		Description: string(make([]byte, 501)),
	})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidParam.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPlanServiceListPlansReturnsUsecaseData(t *testing.T) {
	now := time.Now().UTC()
	svc := newTestPlanService(planRepoFake{
		listFn: func(_ context.Context, ownerID int32) ([]*biz.Plan, error) {
			if ownerID != 7 {
				t.Fatalf("ownerID: got %d want 7", ownerID)
			}
			return []*biz.Plan{{
				ID:          1,
				OwnerID:     7,
				Name:        "Hiking",
				Description: "Mountains",
				CreatedAt:   now,
				UpdatedAt:   now,
			}}, nil
		},
		countFn: func(context.Context, int32) (int64, error) { return 1, nil },
	})

	reply, err := svc.ListPlans(auth.WithAccountID(context.Background(), 7), &v1.ListPlansRequest{})

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if reply == nil || reply.Data == nil {
		t.Fatalf("expected reply data, got %+v", reply)
	}
	if reply.Code != 0 || reply.Message != successMessage("ListPlans") {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if reply.Data.Total != 1 || len(reply.Data.Items) != 1 {
		t.Fatalf("unexpected items: %+v", reply.Data)
	}
	if reply.Data.Items[0].Name != "Hiking" {
		t.Fatalf("unexpected plan: %+v", reply.Data.Items[0])
	}
}

func TestPlanServiceDeletePlanRejectsInvalidID(t *testing.T) {
	svc := newTestPlanService(planRepoFake{})

	reply, err := svc.DeletePlan(auth.WithAccountID(context.Background(), 7), &v1.DeletePlanRequest{Id: 0})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidID.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}
