package service

import (
	"context"
	"strings"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"
)

// mediaUsecase 是 MediaService 对业务层的最小依赖，既方便单元测试，也避免服务层
// 直接感知媒体业务的内部实现。
type mediaUsecase interface {
	PrepareUpload(context.Context, *biz.PrepareUploadInput) (*v1.PrepareUploadReply_Data, error)
	ConfirmUpload(context.Context, *biz.ConfirmUploadInput) (*v1.ConfirmUploadReply_Data, error)
	ListMedia(context.Context, int32) (*v1.ListMediaReply_Data, error)
	GetMedia(context.Context, int32) (*v1.GetMediaReply_Data, error)
	CreateURL(context.Context, int32, string) (*v1.CreateURLReply_Data, error)
	DeleteMedia(context.Context, int32) (*v1.DeleteMediaReply_Data, error)
	BatchDeleteMedia(context.Context, []int32) (*v1.BatchDeleteMediaReply_Data, error)
	ListDeletedMedia(context.Context, int32) (*v1.ListDeletedMediaReply_Data, error)
	RestoreMedia(context.Context, int32) (*v1.RestoreMediaReply_Data, error)
	PermanentlyDeleteMedia(context.Context, int32) (*v1.PermanentlyDeleteMediaReply_Data, error)
	RetryProcessing(context.Context, int32) (*v1.RetryProcessingReply_Data, error)
}

// MediaService 实现 Media 的 gRPC/HTTP 接口。
type MediaService struct {
	v1.UnimplementedMediaServer

	uc mediaUsecase
}

func NewMediaService(uc mediaUsecase) *MediaService {
	return &MediaService{uc: uc}
}

// NewMediaServiceProvider adapts the concrete business usecase for Wire. The
// public constructor keeps the interface boundary used by service tests,
// while this provider gives Wire an explicit concrete dependency graph.
func NewMediaServiceProvider(uc *biz.MediaUsecase) *MediaService {
	return &MediaService{uc: uc}
}

// newMediaServiceWithUsecase 仅供服务层测试注入最小 fake；生产代码统一使用 NewMediaService。
func newMediaServiceWithUsecase(uc mediaUsecase) *MediaService {
	return &MediaService{uc: uc}
}

func (s *MediaService) PrepareUpload(ctx context.Context, req *v1.PrepareUploadRequest) (*v1.PrepareUploadReply, error) {
	input, err := validatePrepareUploadRequest(req)
	if err != nil {
		return nil, err
	}
	data, err := s.uc.PrepareUpload(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.PrepareUploadReply{Code: 0, Message: successMessage("PrepareUpload"), Data: data}, nil
}

func (s *MediaService) ConfirmUpload(ctx context.Context, req *v1.ConfirmUploadRequest) (*v1.ConfirmUploadReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	uploadID := strings.TrimSpace(req.GetUploadId())
	if uploadID == "" {
		return nil, httpErrors.EWithMessage(httpErrors.ErrMissingRequiredField, "upload_id 不能为空")
	}
	data, err := s.uc.ConfirmUpload(ctx, &biz.ConfirmUploadInput{UploadID: uploadID})
	if err != nil {
		return nil, err
	}
	return &v1.ConfirmUploadReply{Code: 0, Message: successMessage("ConfirmUpload"), Data: data}, nil
}

func (s *MediaService) ListMedia(ctx context.Context, req *v1.ListMediaRequest) (*v1.ListMediaReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	eventID, err := validateMediaServiceID(req.GetEventId())
	if err != nil {
		return nil, err
	}
	ctx, err = withListPage(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.ListMedia(ctx, eventID)
	if err != nil {
		return nil, err
	}
	return &v1.ListMediaReply{Code: 0, Message: successMessage("ListMedia"), Data: data}, nil
}

func (s *MediaService) GetMedia(ctx context.Context, req *v1.GetMediaRequest) (*v1.GetMediaReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateMediaServiceID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.GetMedia(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.GetMediaReply{Code: 0, Message: successMessage("GetMedia"), Data: data}, nil
}

func (s *MediaService) CreateURL(ctx context.Context, req *v1.CreateURLRequest) (*v1.CreateURLReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateMediaServiceID(req.GetId())
	if err != nil {
		return nil, err
	}
	usage, err := validateMediaURLUsage(req.GetUsage())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.CreateURL(ctx, id, usage)
	if err != nil {
		return nil, err
	}
	return &v1.CreateURLReply{Code: 0, Message: successMessage("CreateURL"), Data: data}, nil
}

func (s *MediaService) DeleteMedia(ctx context.Context, req *v1.DeleteMediaRequest) (*v1.DeleteMediaReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateMediaServiceID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.DeleteMedia(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.DeleteMediaReply{Code: 0, Message: successMessage("DeleteMedia"), Data: data}, nil
}

func (s *MediaService) BatchDeleteMedia(ctx context.Context, req *v1.BatchDeleteMediaRequest) (*v1.BatchDeleteMediaReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	ids, err := validateMediaServiceIDs(req.GetIds())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.BatchDeleteMedia(ctx, ids)
	if err != nil {
		return nil, err
	}
	return &v1.BatchDeleteMediaReply{Code: 0, Message: successMessage("BatchDeleteMedia"), Data: data}, nil
}

func (s *MediaService) ListDeletedMedia(ctx context.Context, req *v1.ListDeletedMediaRequest) (*v1.ListDeletedMediaReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	eventID, err := validateMediaServiceID(req.GetEventId())
	if err != nil {
		return nil, err
	}
	ctx, err = withListPage(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.ListDeletedMedia(ctx, eventID)
	if err != nil {
		return nil, err
	}
	return &v1.ListDeletedMediaReply{Code: 0, Message: successMessage("ListDeletedMedia"), Data: data}, nil
}

func (s *MediaService) RestoreMedia(ctx context.Context, req *v1.RestoreMediaRequest) (*v1.RestoreMediaReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateMediaServiceID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.RestoreMedia(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.RestoreMediaReply{Code: 0, Message: successMessage("RestoreMedia"), Data: data}, nil
}

func (s *MediaService) PermanentlyDeleteMedia(ctx context.Context, req *v1.PermanentlyDeleteMediaRequest) (*v1.PermanentlyDeleteMediaReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateMediaServiceID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.PermanentlyDeleteMedia(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.PermanentlyDeleteMediaReply{Code: 0, Message: successMessage("PermanentlyDeleteMedia"), Data: data}, nil
}

func (s *MediaService) RetryProcessing(ctx context.Context, req *v1.RetryProcessingRequest) (*v1.RetryProcessingReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateMediaServiceID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.RetryProcessing(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.RetryProcessingReply{Code: 0, Message: successMessage("RetryProcessing"), Data: data}, nil
}

func validatePrepareUploadRequest(req *v1.PrepareUploadRequest) (*biz.PrepareUploadInput, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	eventID, err := validateMediaServiceID(req.GetEventId())
	if err != nil {
		return nil, err
	}
	return &biz.PrepareUploadInput{
		UploadID:     strings.TrimSpace(req.GetUploadId()),
		EventID:      eventID,
		OriginalName: req.GetOriginalName(),
		MimeType:     req.GetMimeType(),
		SizeBytes:    req.GetSizeBytes(),
		Fingerprint:  req.GetFingerprint(),
	}, nil
}

func validateMediaServiceID(id int32) (int32, error) {
	if id <= 0 {
		return 0, httpErrors.E(httpErrors.ErrInvalidID)
	}
	return id, nil
}

func validateMediaServiceIDs(ids []int32) ([]int32, error) {
	if len(ids) == 0 {
		return nil, httpErrors.EWithMessage(httpErrors.ErrMissingRequiredField, "ids 不能为空")
	}
	seen := make(map[int32]struct{}, len(ids))
	validated := make([]int32, 0, len(ids))
	for _, id := range ids {
		validatedID, err := validateMediaServiceID(id)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[validatedID]; ok {
			continue
		}
		seen[validatedID] = struct{}{}
		validated = append(validated, validatedID)
	}
	return validated, nil
}

func validateMediaURLUsage(value string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case "original", "preview", "thumbnail", "cover":
		return normalized, nil
	default:
		return "", httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "usage 必须是 original、preview、thumbnail 或 cover")
	}
}
