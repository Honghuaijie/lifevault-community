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

type Plan struct {
	ID          int32
	OwnerID     int32
	Name        string
	Description string
	EventCount  int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type PlanRepo interface {
	Create(context.Context, int32, *Plan) (*Plan, error)
	GetByID(context.Context, int32, int32) (*Plan, error)
	List(context.Context, int32) ([]*Plan, error)
	Count(context.Context, int32) (int64, error)
	Update(context.Context, int32, *Plan) (*Plan, error)
	Touch(context.Context, int32, int32, time.Time) error
	Delete(context.Context, int32, int32) error
	CountEvents(context.Context, int32, int32, bool) (int64, error)
}

type PlanUsecase struct {
	repo   PlanRepo
	covers CoverRepo
	log    *log.Helper
}

func NewPlanUsecaseWithCovers(repo PlanRepo, covers CoverRepo, logger log.Logger) *PlanUsecase {
	uc := NewPlanUsecase(repo, logger)
	uc.covers = covers
	return uc
}

func NewPlanUsecase(repo PlanRepo, logger log.Logger) *PlanUsecase {
	return &PlanUsecase{
		repo: repo,
		log:  log.NewHelper(logger),
	}
}

func (uc *PlanUsecase) CreatePlan(ctx context.Context, plan *Plan) (*v1.CreatePlanReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	created, err := uc.repo.Create(ctx, ownerID, plan)
	if err != nil {
		return nil, err
	}
	return &v1.CreatePlanReply_Data{Plan: toPlanInfo(created)}, nil
}

func (uc *PlanUsecase) GetPlan(ctx context.Context, id int32) (*v1.GetPlanReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := uc.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	info := toPlanInfo(plan)
	if err := uc.addCovers(ctx, ownerID, []*v1.PlanInfo{info}); err != nil {
		return nil, err
	}
	return &v1.GetPlanReply_Data{Plan: info}, nil
}

func (uc *PlanUsecase) ListPlans(ctx context.Context) (*v1.ListPlansReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	plans, err := uc.repo.List(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	total, err := uc.repo.Count(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	plans, next := paging.Trim(ctx, plans, func(plan *Plan) (time.Time, int32) { return plan.UpdatedAt, plan.ID })
	items := make([]*v1.PlanInfo, 0, len(plans))
	for _, plan := range plans {
		items = append(items, toPlanInfo(plan))
	}
	if err := uc.addCovers(ctx, ownerID, items); err != nil {
		return nil, err
	}
	return &v1.ListPlansReply_Data{
		Items:         items,
		Total:         int32(total),
		NextPageToken: next,
	}, nil
}

func (uc *PlanUsecase) UpdatePlan(ctx context.Context, plan *Plan) (*v1.UpdatePlanReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	updated, err := uc.repo.Update(ctx, ownerID, plan)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return &v1.UpdatePlanReply_Data{Plan: toPlanInfo(updated)}, nil
}

func (uc *PlanUsecase) DeletePlan(ctx context.Context, id int32) (*v1.DeletePlanReply_Data, error) {
	ownerID, err := authctx.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	if err := uc.repo.Delete(ctx, ownerID, id); err != nil {
		return nil, err
	}
	return &v1.DeletePlanReply_Data{Id: id}, nil
}

func toPlanInfo(plan *Plan) *v1.PlanInfo {
	if plan == nil {
		return nil
	}
	return &v1.PlanInfo{
		Id:          plan.ID,
		Name:        plan.Name,
		Description: plan.Description,
		CreatedAt:   formatTime(plan.CreatedAt),
		UpdatedAt:   formatTime(plan.UpdatedAt),
		EventCount:  plan.EventCount,
	}
}
