package data

import (
	"context"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MediaRepo struct {
	data *Data
	log  *log.Helper
}

func NewMediaRepo(data *Data, logger log.Logger) biz.MediaRepo {
	return &MediaRepo{
		data: data,
		log:  log.NewHelper(logger),
	}
}

func (r *MediaRepo) Create(ctx context.Context, media *biz.Media) (*biz.Media, error) {
	model := &Media{
		OwnerID:          uint64(media.OwnerID),
		EventID:          uint64(media.EventID),
		OriginalName:     media.OriginalName,
		Extension:        media.Extension,
		MimeType:         media.MimeType,
		MediaType:        media.MediaType,
		SizeBytes:        media.SizeBytes,
		SHA256:           media.SHA256,
		Fingerprint:      media.Fingerprint,
		OriginalKey:      media.OriginalKey,
		PreviewKey:       media.PreviewKey,
		ThumbnailKey:     media.ThumbnailKey,
		CoverKey:         media.CoverKey,
		UploadStatus:     media.UploadStatus,
		ProcessingStatus: media.ProcessingStatus,
		ProcessingError:  media.ProcessingError,
		ProcessedAt:      media.ProcessedAt,
		DeletedAt:        media.DeletedAt,
		PurgeAt:          media.PurgeAt,
		PurgingAt:        media.PurgingAt,
	}
	if err := r.data.DB(ctx).WithContext(ctx).Create(model).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizMedia(model)
}

func (r *MediaRepo) GetByID(ctx context.Context, ownerID int32, id int32) (*biz.Media, error) {
	var model Media
	err := r.data.DB(ctx).WithContext(ctx).
		Where("id = ? AND owner_id = ? AND deleted_at IS NULL", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizMedia(&model)
}

// GetByIDForUpdate 在事件行锁之后锁定媒体，防止删除或处理状态更新绕过校验。
func (r *MediaRepo) GetByIDForUpdate(ctx context.Context, ownerID int32, id int32) (*biz.Media, error) {
	var model Media
	err := r.data.DB(ctx).WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND owner_id = ? AND deleted_at IS NULL", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizMedia(&model)
}

func (r *MediaRepo) GetDeletedByID(ctx context.Context, ownerID int32, id int32) (*biz.Media, error) {
	var model Media
	err := r.data.DB(ctx).WithContext(ctx).
		Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizMedia(&model)
}

// GetDeletedByIDForUpdate rechecks and locks a deleted media row after the
// caller has locked its owning event, preserving event-before-media ordering.
func (r *MediaRepo) GetDeletedByIDForUpdate(ctx context.Context, ownerID int32, id int32) (*biz.Media, error) {
	var model Media
	err := r.data.DB(ctx).WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizMedia(&model)
}

func (r *MediaRepo) ListByEvent(ctx context.Context, ownerID int32, eventID int32, includeDeleted bool) ([]*biz.Media, error) {
	query := r.data.DB(ctx).WithContext(ctx).
		Where("owner_id = ? AND event_id = ?", uint64(ownerID), uint64(eventID)).
		Order("created_at ASC, id ASC")
	if includeDeleted {
		query = query.Where("deleted_at IS NOT NULL")
	} else {
		query = query.Where("deleted_at IS NULL")
	}
	var models []*Media
	if err := applyPage(ctx, query, "created_at", true).Find(&models).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizMediaList(models)
}

func (r *MediaRepo) FindByEventFingerprint(ctx context.Context, ownerID int32, eventID int32, fingerprint string) (*biz.Media, error) {
	var model Media
	err := r.data.DB(ctx).WithContext(ctx).
		Where("owner_id = ? AND event_id = ? AND fingerprint = ?", uint64(ownerID), uint64(eventID), fingerprint).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizMedia(&model)
}

func (r *MediaRepo) UpdateProcessing(ctx context.Context, ownerID int32, id int32, patch *biz.MediaProcessingPatch) (*biz.Media, error) {
	if patch == nil {
		return r.GetByID(ctx, ownerID, id)
	}
	updates := map[string]any{
		"processing_status": patch.ProcessingStatus,
	}
	if patch.ProcessingError != nil {
		updates["processing_error"] = *patch.ProcessingError
	}
	if patch.ProcessedAt != nil {
		updates["processed_at"] = *patch.ProcessedAt
	}
	if patch.PreviewKey != nil {
		updates["preview_key"] = *patch.PreviewKey
	}
	if patch.ThumbnailKey != nil {
		updates["thumbnail_key"] = *patch.ThumbnailKey
	}
	if patch.CoverKey != nil {
		updates["cover_key"] = *patch.CoverKey
	}
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Media{}).
		Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
		Updates(updates)
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return r.GetByID(ctx, ownerID, id)
}

func (r *MediaRepo) SoftDelete(ctx context.Context, ownerID int32, id int32, deletedAt time.Time, purgeAt time.Time) (*biz.Media, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Media{}).
		Where("id = ? AND owner_id = ? AND deleted_at IS NULL", uint64(id), uint64(ownerID)).
		Updates(map[string]any{
			"deleted_at": deletedAt,
			"purge_at":   purgeAt,
			"updated_at": deletedAt,
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return r.GetDeletedByID(ctx, ownerID, id)
}

func (r *MediaRepo) SoftDeleteBatch(ctx context.Context, ownerID int32, ids []int32, deletedAt time.Time, purgeAt time.Time) ([]*biz.Media, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	db := r.data.DB(ctx).WithContext(ctx)

	var activeCount int64
	if err := db.Model(&Media{}).
		Where("owner_id = ? AND deleted_at IS NULL AND id IN ?", uint64(ownerID), ids).
		Count(&activeCount).Error; err != nil {
		return nil, convertRepoError(err)
	}
	if activeCount != int64(len(ids)) {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}

	result := db.Model(&Media{}).
		Where("owner_id = ? AND deleted_at IS NULL AND id IN ?", uint64(ownerID), ids).
		Updates(map[string]any{
			"deleted_at": deletedAt,
			"purge_at":   purgeAt,
			"updated_at": deletedAt,
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected != int64(len(ids)) {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}

	var models []*Media
	if err := db.Where("owner_id = ? AND deleted_at IS NOT NULL AND id IN ?", uint64(ownerID), ids).
		Order("id ASC").Find(&models).Error; err != nil {
		return nil, convertRepoError(err)
	}
	if len(models) != len(ids) {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return toBizMediaList(models)
}

func (r *MediaRepo) Restore(ctx context.Context, ownerID int32, id int32) (*biz.Media, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Media{}).
		Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL AND purging_at IS NULL", uint64(id), uint64(ownerID)).
		Updates(map[string]any{
			"deleted_at": nil,
			"purge_at":   nil,
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return r.GetByID(ctx, ownerID, id)
}

func (r *MediaRepo) ClaimForPurge(ctx context.Context, ownerID int32, id int32) (*biz.Media, error) {
	var model Media
	err := r.data.execInTx(ctx, func(txCtx context.Context) error {
		db := r.data.DB(txCtx).WithContext(txCtx)
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL", uint64(id), uint64(ownerID)).
			First(&model).Error; err != nil {
			if isNotFound(err) {
				return nil
			}
			return convertRepoError(err)
		}
		if model.PurgingAt == nil {
			now := time.Now().UTC()
			if err := db.Model(&Media{}).
				Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL AND purging_at IS NULL", uint64(id), uint64(ownerID)).
				Update("purging_at", now).Error; err != nil {
				return convertRepoError(err)
			}
			model.PurgingAt = &now
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if model.ID == 0 {
		return nil, nil
	}
	return toBizMedia(&model)
}

func (r *MediaRepo) PermanentlyDelete(ctx context.Context, ownerID int32, id int32) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Unscoped().
		Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL AND purging_at IS NOT NULL", uint64(id), uint64(ownerID)).
		Delete(&Media{})
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	return nil
}

func (r *MediaRepo) ListPurgeDue(ctx context.Context, ownerID int32, before time.Time, limit int) ([]*biz.Media, error) {
	if limit <= 0 {
		limit = 50
	}
	var models []*Media
	if err := r.data.DB(ctx).WithContext(ctx).
		Where("owner_id = ? AND deleted_at IS NOT NULL AND (purging_at IS NOT NULL OR (purge_at IS NOT NULL AND purge_at <= ?))", uint64(ownerID), before).
		Order("purge_at ASC, id ASC").
		Limit(limit).
		Find(&models).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizMediaList(models)
}

// ListPurgeDuePage is the recycle worker's bounded global scan. Primary-key
// order lets the worker advance past tombstones that need another COS retry.
func (r *MediaRepo) ListPurgeDuePage(ctx context.Context, before time.Time, afterID int32, limit int) ([]*biz.Media, error) {
	if limit <= 0 {
		limit = 50
	}
	var models []*Media
	if err := r.data.DB(ctx).WithContext(ctx).
		Where("id > ? AND deleted_at IS NOT NULL AND (purging_at IS NOT NULL OR (purge_at IS NOT NULL AND purge_at <= ?))", uint64(afterID), before).
		Order("id ASC").Limit(limit).Find(&models).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizMediaList(models)
}

func (r *MediaRepo) ListOwnersWithPurgeDue(ctx context.Context, before time.Time, limit int) ([]int32, error) {
	if limit <= 0 {
		limit = 100
	}
	type row struct {
		OwnerID uint64
	}
	rows := make([]row, 0, limit)
	if err := r.data.DB(ctx).WithContext(ctx).
		Model(&Media{}).
		Select("DISTINCT owner_id").
		Where("deleted_at IS NOT NULL AND (purging_at IS NOT NULL OR (purge_at IS NOT NULL AND purge_at <= ?))", before).
		Order("owner_id ASC").
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, convertRepoError(err)
	}
	ownerIDs := make([]int32, 0, len(rows))
	for _, item := range rows {
		ownerID, err := narrowUint64ToInt32(item.OwnerID, "media.owner_id")
		if err != nil {
			return nil, err
		}
		ownerIDs = append(ownerIDs, ownerID)
	}
	return ownerIDs, nil
}

func (r *MediaRepo) CountByEvent(ctx context.Context, ownerID int32, eventID int32, includeDeleted bool) (int64, error) {
	query := r.data.DB(ctx).WithContext(ctx).
		Model(&Media{}).
		Where("owner_id = ? AND event_id = ?", uint64(ownerID), uint64(eventID))
	if !includeDeleted {
		query = query.Where("deleted_at IS NULL")
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, convertRepoError(err)
	}
	return count, nil
}

func (r *MediaRepo) CountDeletedByEvent(ctx context.Context, ownerID int32, eventID int32) (int64, error) {
	var count int64
	if err := r.data.DB(ctx).WithContext(ctx).Model(&Media{}).
		Where("owner_id = ? AND event_id = ? AND deleted_at IS NOT NULL", uint64(ownerID), uint64(eventID)).
		Count(&count).Error; err != nil {
		return 0, convertRepoError(err)
	}
	return count, nil
}

func toBizMediaList(models []*Media) ([]*biz.Media, error) {
	items := make([]*biz.Media, 0, len(models))
	for _, model := range models {
		item, err := toBizMedia(model)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func toBizMedia(model *Media) (*biz.Media, error) {
	if model == nil {
		return nil, nil
	}
	id, err := narrowUint64ToInt32(model.ID, "media.id")
	if err != nil {
		return nil, err
	}
	ownerID, err := narrowUint64ToInt32(model.OwnerID, "media.owner_id")
	if err != nil {
		return nil, err
	}
	eventID, err := narrowUint64ToInt32(model.EventID, "media.event_id")
	if err != nil {
		return nil, err
	}
	return &biz.Media{
		ID:               id,
		OwnerID:          ownerID,
		EventID:          eventID,
		OriginalName:     model.OriginalName,
		Extension:        model.Extension,
		MimeType:         model.MimeType,
		MediaType:        model.MediaType,
		SizeBytes:        model.SizeBytes,
		SHA256:           model.SHA256,
		Fingerprint:      model.Fingerprint,
		OriginalKey:      model.OriginalKey,
		PreviewKey:       model.PreviewKey,
		ThumbnailKey:     model.ThumbnailKey,
		CoverKey:         model.CoverKey,
		UploadStatus:     model.UploadStatus,
		ProcessingStatus: model.ProcessingStatus,
		ProcessingError:  model.ProcessingError,
		ProcessedAt:      model.ProcessedAt,
		DeletedAt:        model.DeletedAt,
		PurgeAt:          model.PurgeAt,
		PurgingAt:        model.PurgingAt,
		CreatedAt:        model.CreatedAt,
		UpdatedAt:        model.UpdatedAt,
	}, nil
}

func mediaOwnedQuery(db *gorm.DB, ownerID int32) *gorm.DB {
	return db.Joins("JOIN media ON media.id = media_processing_jobs.media_id").
		Where("media.owner_id = ?", uint64(ownerID))
}
