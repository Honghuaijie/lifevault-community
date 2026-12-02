package service

import (
	"context"
	"strings"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"
)

type PlanService struct {
	v1.UnimplementedPlanServer

	uc *biz.PlanUsecase
}

func NewPlanService(uc *biz.PlanUsecase) *PlanService {
	return &PlanService{uc: uc}
}

func (s *PlanService) CreatePlan(ctx context.Context, req *v1.CreatePlanRequest) (*v1.CreatePlanReply, error) {
	input, err := validateCreatePlanRequest(req)
	if err != nil {
		return nil, err
	}
	data, err := s.uc.CreatePlan(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.CreatePlanReply{Code: 0, Message: successMessage("CreatePlan"), Data: data}, nil
}

func (s *PlanService) GetPlan(ctx context.Context, req *v1.GetPlanRequest) (*v1.GetPlanReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validatePlanID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.GetPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.GetPlanReply{Code: 0, Message: successMessage("GetPlan"), Data: data}, nil
}

func (s *PlanService) ListPlans(ctx context.Context, req *v1.ListPlansRequest) (*v1.ListPlansReply, error) {
	if req == nil {
		req = &v1.ListPlansRequest{}
	}
	ctx, err := withListPage(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.ListPlans(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListPlansReply{Code: 0, Message: successMessage("ListPlans"), Data: data}, nil
}

func (s *PlanService) UpdatePlan(ctx context.Context, req *v1.UpdatePlanRequest) (*v1.UpdatePlanReply, error) {
	input, err := validateUpdatePlanRequest(req)
	if err != nil {
		return nil, err
	}
	data, err := s.uc.UpdatePlan(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.UpdatePlanReply{Code: 0, Message: successMessage("UpdatePlan"), Data: data}, nil
}

func (s *PlanService) DeletePlan(ctx context.Context, req *v1.DeletePlanRequest) (*v1.DeletePlanReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validatePlanID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.DeletePlan(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.DeletePlanReply{Code: 0, Message: successMessage("DeletePlan"), Data: data}, nil
}

func validateCreatePlanRequest(req *v1.CreatePlanRequest) (*biz.Plan, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	name, description, err := validatePlanPayload(req.GetName(), req.GetDescription())
	if err != nil {
		return nil, err
	}
	return &biz.Plan{Name: name, Description: description}, nil
}

func validateUpdatePlanRequest(req *v1.UpdatePlanRequest) (*biz.Plan, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validatePlanID(req.GetId())
	if err != nil {
		return nil, err
	}
	name, description, err := validatePlanPayload(req.GetName(), req.GetDescription())
	if err != nil {
		return nil, err
	}
	return &biz.Plan{ID: id, Name: name, Description: description}, nil
}

func validatePlanID(id int32) (int32, error) {
	if id <= 0 {
		return 0, httpErrors.E(httpErrors.ErrInvalidID)
	}
	return id, nil
}

func validatePlanPayload(name string, description string) (string, string, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return "", "", httpErrors.EWithMessage(httpErrors.ErrMissingRequiredField, "name 不能为空")
	}
	if len([]rune(trimmedName)) > 100 {
		return "", "", httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "name 长度不能超过 100")
	}
	if len([]rune(description)) > 500 {
		return "", "", httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "description 长度不能超过 500")
	}
	return trimmedName, strings.TrimSpace(description), nil
}
