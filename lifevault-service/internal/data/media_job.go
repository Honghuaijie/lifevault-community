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

type MediaJobRepo struct {
	data *Data
	log  *log.Helper
}

func NewMediaJobRepo(data *Data, logger log.Logger) biz.MediaJobRepo {
	return &MediaJobRepo{
		data: data,
		log:  log.NewHelper(logger),
	}
}

func (r *MediaJobRepo) CreateIfAbsent(ctx context.Context, ownerID int32, job *biz.MediaProcessingJob) (*biz.MediaProcessingJob, error) {
	if err := ensureOwnedMediaExists(r.data.DB(ctx).WithContext(ctx), ownerID, job.MediaID); err != nil {
		return nil, err
	}
	if _, err := r.getByMediaAndType(ctx, ownerID, job.MediaID, job.JobType); err != nil {
		return nil, err
	}
	model := &MediaProcessingJob{
		MediaID:     uint64(job.MediaID),
		JobType:     job.JobType,
		Status:      job.Status,
		Attempts:    job.Attempts,
		MaxAttempts: job.MaxAttempts,
		NextRunAt:   optionalJobTime(job.NextRunAt),
		LockedAt:    job.LockedAt,
		LockedBy:    job.LockedBy,
		LastError:   job.LastError,
	}
	if err := r.data.DB(ctx).WithContext(ctx).Create(model).Error; err != nil {
		if !isDuplicateError(err) {
			return nil, convertRepoError(err)
		}
		return r.getByMediaAndType(ctx, ownerID, job.MediaID, job.JobType)
	}
	return r.getByID(ctx, ownerID, int32(model.ID))
}

func (r *MediaJobRepo) ResetFailedForRetry(ctx context.Context, ownerID int32, mediaID int32, jobType string, nextRunAt time.Time) (*biz.MediaProcessingJob, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&MediaProcessingJob{}).
		Where("media_processing_jobs.media_id = ? AND media_processing_jobs.media_id IN (SELECT id FROM media WHERE owner_id = ?) AND media_processing_jobs.job_type = ? AND media_processing_jobs.status = ?",
			uint64(mediaID), uint64(ownerID), jobType, biz.MediaJobStatusFailed).
		Updates(map[string]any{
			"status":      biz.MediaJobStatusPending,
			"attempts":    0,
			"next_run_at": nextRunAt,
			"locked_at":   nil,
			"locked_by":   "",
			"last_error":  "",
			"updated_at":  nextRunAt,
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return r.getByMediaAndType(ctx, ownerID, mediaID, jobType)
}

func (r *MediaJobRepo) ListByMediaID(ctx context.Context, ownerID int32, mediaID int32) ([]*biz.MediaProcessingJob, error) {
	var models []*MediaProcessingJob
	if err := mediaOwnedQuery(r.data.DB(ctx).WithContext(ctx), ownerID).
		Where("media_processing_jobs.media_id = ?", uint64(mediaID)).
		Order("id ASC").
		Find(&models).Error; err != nil {
		return nil, convertRepoError(err)
	}
	items := make([]*biz.MediaProcessingJob, 0, len(models))
	for _, model := range models {
		item, err := toBizMediaJob(model)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *MediaJobRepo) AcquireNextRunnable(ctx context.Context, ownerID int32, now time.Time, leaseTTL time.Duration, workerID string) (*biz.MediaProcessingJob, error) {
	var acquired *biz.MediaProcessingJob
	err := r.data.execInTx(ctx, func(txCtx context.Context) error {
		db := r.data.DB(txCtx).WithContext(txCtx)
		expiredLeaseAt := now.Add(-leaseTTL)

		var model MediaProcessingJob
		findErr := mediaOwnedQuery(db, ownerID).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("(media_processing_jobs.status = ? AND media_processing_jobs.next_run_at <= ?) OR (media_processing_jobs.status = ? AND media_processing_jobs.locked_at IS NOT NULL AND media_processing_jobs.locked_at <= ?)",
				biz.MediaJobStatusPending, now,
				biz.MediaJobStatusRunning, expiredLeaseAt,
			).
			Order("media_processing_jobs.next_run_at ASC, media_processing_jobs.id ASC").
			First(&model).Error
		if findErr != nil {
			if isNotFound(findErr) {
				return nil
			}
			return convertRepoError(findErr)
		}

		result := db.Model(&MediaProcessingJob{}).
			Where("media_processing_jobs.id = ? AND media_processing_jobs.media_id IN (SELECT id FROM media WHERE owner_id = ?)", model.ID, uint64(ownerID)).
			Updates(map[string]any{
				"status":     biz.MediaJobStatusRunning,
				"locked_at":  now,
				"locked_by":  workerID,
				"updated_at": now,
			})
		if result.Error != nil {
			return convertRepoError(result.Error)
		}
		if result.RowsAffected == 0 {
			return httpErrors.E(httpErrors.ErrConflict)
		}

		model.Status = biz.MediaJobStatusRunning
		model.LockedAt = &now
		model.LockedBy = workerID
		acquired, _ = toBizMediaJob(&model)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return acquired, nil
}

func (r *MediaJobRepo) ListOwnersWithRunnableJobs(ctx context.Context, now time.Time, leaseTTL time.Duration, limit int) ([]int32, error) {
	if limit <= 0 {
		limit = 100
	}
	expiredLeaseAt := now.Add(-leaseTTL)
	type row struct {
		OwnerID uint64
	}
	rows := make([]row, 0, limit)
	if err := r.data.DB(ctx).WithContext(ctx).
		Table("media_processing_jobs").
		Select("DISTINCT media.owner_id AS owner_id").
		Joins("JOIN media ON media.id = media_processing_jobs.media_id").
		Where("(media_processing_jobs.status = ? AND media_processing_jobs.next_run_at <= ?) OR (media_processing_jobs.status = ? AND media_processing_jobs.locked_at IS NOT NULL AND media_processing_jobs.locked_at <= ?)",
			biz.MediaJobStatusPending, now,
			biz.MediaJobStatusRunning, expiredLeaseAt,
		).
		Order("media.owner_id ASC").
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

func (r *MediaJobRepo) MarkSucceeded(ctx context.Context, ownerID int32, id int32, workerID string, finishedAt time.Time) (*biz.MediaProcessingJob, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&MediaProcessingJob{}).
		Where("media_processing_jobs.id = ? AND media_processing_jobs.media_id IN (SELECT id FROM media WHERE owner_id = ?) AND media_processing_jobs.status = ? AND media_processing_jobs.locked_by = ?",
			uint64(id), uint64(ownerID), biz.MediaJobStatusRunning, workerID).
		Updates(map[string]any{
			"status":     biz.MediaJobStatusSuccess,
			"locked_at":  nil,
			"locked_by":  "",
			"last_error": "",
			"updated_at": finishedAt,
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrConflict)
	}
	return r.getByID(ctx, ownerID, id)
}

func (r *MediaJobRepo) MarkFailed(ctx context.Context, ownerID int32, id int32, workerID string, lastError string, finishedAt time.Time, nextRunAt *time.Time) (*biz.MediaProcessingJob, error) {
	status := biz.MediaJobStatusFailed
	var nextRunValue *time.Time
	if nextRunAt != nil {
		status = biz.MediaJobStatusPending
		nextRunValue = nextRunAt
	}

	result := r.data.DB(ctx).WithContext(ctx).
		Model(&MediaProcessingJob{}).
		Where("media_processing_jobs.id = ? AND media_processing_jobs.media_id IN (SELECT id FROM media WHERE owner_id = ?) AND media_processing_jobs.status = ? AND media_processing_jobs.locked_by = ?",
			uint64(id), uint64(ownerID), biz.MediaJobStatusRunning, workerID).
		Updates(map[string]any{
			"status":      status,
			"attempts":    gormExpr("attempts + ?", 1),
			"last_error":  lastError,
			"next_run_at": nextRunValue,
			"locked_at":   nil,
			"locked_by":   "",
			"updated_at":  finishedAt,
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrConflict)
	}
	return r.getByID(ctx, ownerID, id)
}

func (r *MediaJobRepo) getByID(ctx context.Context, ownerID int32, id int32) (*biz.MediaProcessingJob, error) {
	var model MediaProcessingJob
	if err := mediaOwnedQuery(r.data.DB(ctx).WithContext(ctx), ownerID).
		Where("media_processing_jobs.id = ?", uint64(id)).
		First(&model).Error; err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizMediaJob(&model)
}

func (r *MediaJobRepo) getByMediaAndType(ctx context.Context, ownerID int32, mediaID int32, jobType string) (*biz.MediaProcessingJob, error) {
	var model MediaProcessingJob
	if err := mediaOwnedQuery(r.data.DB(ctx).WithContext(ctx), ownerID).
		Where("media_processing_jobs.media_id = ? AND media_processing_jobs.job_type = ?", uint64(mediaID), jobType).
		First(&model).Error; err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizMediaJob(&model)
}

func toBizMediaJob(model *MediaProcessingJob) (*biz.MediaProcessingJob, error) {
	if model == nil {
		return nil, nil
	}
	id, err := narrowUint64ToInt32(model.ID, "media_processing_job.id")
	if err != nil {
		return nil, err
	}
	mediaID, err := narrowUint64ToInt32(model.MediaID, "media_processing_job.media_id")
	if err != nil {
		return nil, err
	}
	return &biz.MediaProcessingJob{
		ID:          id,
		MediaID:     mediaID,
		JobType:     model.JobType,
		Status:      model.Status,
		Attempts:    model.Attempts,
		MaxAttempts: model.MaxAttempts,
		NextRunAt:   jobTimeValue(model.NextRunAt),
		LockedAt:    model.LockedAt,
		LockedBy:    model.LockedBy,
		LastError:   model.LastError,
		CreatedAt:   model.CreatedAt,
		UpdatedAt:   model.UpdatedAt,
	}, nil
}

func gormExpr(query string, args ...any) clause.Expr {
	return clause.Expr{SQL: query, Vars: args}
}

func ensureOwnedMediaExists(db *gorm.DB, ownerID int32, mediaID int32) error {
	var count int64
	if err := db.Model(&Media{}).
		Where("id = ? AND owner_id = ?", uint64(mediaID), uint64(ownerID)).
		Count(&count).Error; err != nil {
		return convertRepoError(err)
	}
	if count == 0 {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	return nil
}

func optionalJobTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}
func jobTimeValue(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}
