package data

import (
	"context"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
)

type MediaUploadSessionRepo struct {
	data *Data
	log  *log.Helper
}

func NewMediaUploadSessionRepo(data *Data, logger log.Logger) biz.MediaUploadSessionRepo {
	return &MediaUploadSessionRepo{
		data: data,
		log:  log.NewHelper(logger),
	}
}

func (r *MediaUploadSessionRepo) Create(ctx context.Context, session *biz.MediaUploadSession) (*biz.MediaUploadSession, error) {
	eventID := uint64(session.EventID)
	model := &MediaUploadSession{
		ID:           session.ID,
		OwnerID:      uint64(session.OwnerID),
		EventID:      &eventID,
		ObjectKey:    session.ObjectKey,
		OriginalName: session.OriginalName,
		MimeType:     session.MimeType,
		MediaType:    session.MediaType,
		SizeBytes:    session.SizeBytes,
		SHA256:       session.SHA256,
		Fingerprint:  session.Fingerprint,
		Status:       session.Status,
		ExpiresAt:    session.ExpiresAt,
		ConfirmedAt:  session.ConfirmedAt,
	}
	if err := r.data.DB(ctx).WithContext(ctx).Create(model).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizMediaUploadSession(model)
}

func (r *MediaUploadSessionRepo) GetByID(ctx context.Context, ownerID int32, id string) (*biz.MediaUploadSession, error) {
	var model MediaUploadSession
	err := r.data.DB(ctx).WithContext(ctx).
		Where("id = ? AND owner_id = ?", id, uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizMediaUploadSession(&model)
}

func (r *MediaUploadSessionRepo) ConfirmIssued(ctx context.Context, ownerID int32, id string, confirmedAt time.Time) (*biz.MediaUploadSession, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&MediaUploadSession{}).
		Where("id = ? AND owner_id = ? AND status = ? AND expires_at > UTC_TIMESTAMP(3)", id, uint64(ownerID), biz.MediaUploadSessionStatusIssued).
		Updates(map[string]any{
			"status":       biz.MediaUploadSessionStatusConfirmed,
			"confirmed_at": confirmedAt,
			"updated_at":   confirmedAt,
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrConflict)
	}
	return r.GetByID(ctx, ownerID, id)
}

func toBizMediaUploadSession(model *MediaUploadSession) (*biz.MediaUploadSession, error) {
	if model == nil {
		return nil, nil
	}
	ownerID, err := narrowUint64ToInt32(model.OwnerID, "media_upload_session.owner_id")
	if err != nil {
		return nil, err
	}
	var eventID int32
	if model.EventID != nil {
		var err error
		eventID, err = narrowUint64ToInt32(*model.EventID, "media_upload_session.event_id")
		if err != nil {
			return nil, err
		}
	}
	return &biz.MediaUploadSession{
		ID:           model.ID,
		OwnerID:      ownerID,
		EventID:      eventID,
		ObjectKey:    model.ObjectKey,
		OriginalName: model.OriginalName,
		MimeType:     model.MimeType,
		MediaType:    model.MediaType,
		SizeBytes:    model.SizeBytes,
		SHA256:       model.SHA256,
		Fingerprint:  model.Fingerprint,
		Status:       model.Status,
		ExpiresAt:    model.ExpiresAt,
		ConfirmedAt:  model.ConfirmedAt,
		CreatedAt:    model.CreatedAt,
		UpdatedAt:    model.UpdatedAt,
	}, nil
}
