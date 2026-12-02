package data

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"
)

var _ biz.MediaLeaseRepo = (*MediaJobRepo)(nil)

func leaseConflict() error { return httpErrors.E(httpErrors.ErrConflict) }
func databaseNow(db *gorm.DB) (time.Time, error) {
	var now time.Time
	err := db.Raw("SELECT UTC_TIMESTAMP(3)").Scan(&now).Error
	return now, err
}

func (r *MediaJobRepo) ListMediaLeaseOwners(ctx context.Context) ([]int32, error) {
	var owners []int32
	err := r.data.DB(ctx).WithContext(ctx).Table("media_processing_jobs AS j").Distinct("m.owner_id").Joins("JOIN media m ON m.id=j.media_id").
		Where("j.job_type=? AND ((j.status IN ? AND (j.next_run_at IS NULL OR j.next_run_at <= UTC_TIMESTAMP(3))) OR (j.status = ? AND j.lease_expires_at <= UTC_TIMESTAMP(3)))", biz.MediaJobTypeProcessV2, []string{"pending", "retry_wait"}, "running").
		Order("m.owner_id").Pluck("m.owner_id", &owners).Error
	return owners, err
}

func (r *MediaJobRepo) HasActiveMediaLease(ctx context.Context, owner, mediaID int32) (bool, error) {
	var count int64
	err := r.data.DB(ctx).WithContext(ctx).
		Table("media_processing_jobs AS j").
		Joins("JOIN media m ON m.id = j.media_id").
		Where("m.owner_id = ? AND m.id = ? AND j.status = ?", uint64(owner), uint64(mediaID), biz.MediaJobStatusRunning).
		Count(&count).Error
	return count > 0, convertRepoError(err)
}

func (r *MediaJobRepo) ResumePausedForRestore(ctx context.Context, owner, mediaID int32, now time.Time) error {
	return r.data.execInTx(ctx, func(txCtx context.Context) error {
		db := r.data.DB(txCtx).WithContext(txCtx)
		var media Media
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND deleted_at IS NULL AND purging_at IS NULL", uint64(mediaID), uint64(owner)).
			First(&media).Error; err != nil {
			return convertRepoError(err)
		}
		result := db.Model(&MediaProcessingJob{}).
			Where("media_id = ? AND job_type = ? AND status = ? AND attempts < max_attempts", uint64(mediaID), biz.MediaJobTypeProcessV2, biz.MediaJobStatusPausedDeleted).
			Updates(map[string]any{
				"status":           biz.MediaJobStatusPending,
				"next_run_at":      now,
				"locked_at":        nil,
				"locked_by":        "",
				"lease_token":      "",
				"lease_expires_at": nil,
				"updated_at":       now,
			})
		if result.Error != nil {
			return convertRepoError(result.Error)
		}
		if result.RowsAffected > 0 {
			if err := db.Model(&Media{}).Where("id = ? AND owner_id = ?", uint64(mediaID), uint64(owner)).Update("processing_status", biz.MediaProcessingStatusPending).Error; err != nil {
				return convertRepoError(err)
			}
		}
		return nil
	})
}

// withLockedLease always locks media before job, matching deletion lock order.
func (r *MediaJobRepo) withLockedLease(ctx context.Context, owner, id int32, fn func(*gorm.DB, *Media, *MediaProcessingJob, time.Time) error) error {
	return r.data.execInTx(ctx, func(tx context.Context) error {
		db := r.data.DB(tx).WithContext(tx)
		var candidate MediaProcessingJob
		if err := db.Where("id=? AND job_type=?", id, biz.MediaJobTypeProcessV2).First(&candidate).Error; err != nil {
			return err
		}
		var media Media
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND owner_id=?", candidate.MediaID, owner).First(&media).Error; err != nil {
			return err
		}
		var job MediaProcessingJob
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND media_id=?", id, media.ID).First(&job).Error; err != nil {
			return err
		}
		now, err := databaseNow(db)
		if err != nil {
			return err
		}
		return fn(db, &media, &job, now)
	})
}

func (r *MediaJobRepo) AcquireMediaLease(ctx context.Context, owner int32, worker string, ttl time.Duration) (*biz.MediaLease, error) {
	if ttl <= 0 || worker == "" {
		return nil, fmt.Errorf("invalid lease options")
	}
	var ids []int32
	err := r.data.DB(ctx).WithContext(ctx).Table("media_processing_jobs AS j").Joins("JOIN media m ON m.id=j.media_id").Where("m.owner_id=? AND m.deleted_at IS NULL AND m.purging_at IS NULL AND m.upload_status=? AND j.job_type=? AND j.status=? AND j.attempts<j.max_attempts", owner, "confirmed", biz.MediaJobTypeProcessV2, "pending").Order("j.id").Limit(16).Pluck("j.id", &ids).Error
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		var acquired *biz.MediaLease
		err = r.withLockedLease(ctx, owner, id, func(db *gorm.DB, m *Media, j *MediaProcessingJob, now time.Time) error {
			if j.Status != "pending" || j.Attempts >= j.MaxAttempts || m.DeletedAt != nil || m.PurgingAt != nil || m.UploadStatus != "confirmed" {
				return nil
			}
			token := uuid.NewString()
			expires := now.Add(ttl)
			if err := db.Model(j).Updates(map[string]any{"status": "running", "attempts": gorm.Expr("attempts + 1"), "next_run_at": nil, "locked_at": now, "locked_by": worker, "lease_token": token, "lease_expires_at": expires}).Error; err != nil {
				return err
			}
			if err := db.Model(m).Update("processing_status", "processing").Error; err != nil {
				return err
			}
			// Updates mutates scalar model fields; reload the expression-backed attempts.
			if err := db.First(j, j.ID).Error; err != nil {
				return err
			}
			job, err := toBizMediaJob(j)
			if err != nil {
				return err
			}
			acquired = &biz.MediaLease{MediaProcessingJob: *job, LeaseToken: token, LeaseExpiresAt: &expires, ResultKey: j.ResultKey, ResultETag: j.ResultETag, ResultSizeBytes: j.ResultSizeBytes}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if acquired != nil {
			return acquired, nil
		}
	}
	return nil, nil
}

func validMediaLease(j *MediaProcessingJob, token string, now time.Time) bool {
	return token != "" && j.Status == "running" && j.LeaseToken == token && j.LeaseExpiresAt != nil && j.LeaseExpiresAt.After(now)
}
func clearLease(status string) map[string]any {
	return map[string]any{"status": status, "next_run_at": nil, "locked_at": nil, "locked_by": "", "lease_token": "", "lease_expires_at": nil}
}
func cancelPurgingLease(db *gorm.DB, j *MediaProcessingJob) error {
	return db.Model(j).Updates(clearLease(biz.MediaJobStatusCancelled)).Error
}
func pauseDeletedMediaLease(db *gorm.DB, j *MediaProcessingJob) error {
	return db.Model(j).Updates(clearLease(biz.MediaJobStatusPausedDeleted)).Error
}

func (r *MediaJobRepo) RenewMediaLease(ctx context.Context, owner, id int32, token string, ttl time.Duration) error {
	if ttl <= 0 {
		return leaseConflict()
	}
	return r.withLockedLease(ctx, owner, id, func(db *gorm.DB, m *Media, j *MediaProcessingJob, now time.Time) error {
		if !validMediaLease(j, token, now) || m.DeletedAt != nil || m.PurgingAt != nil {
			return leaseConflict()
		}
		return db.Model(j).Updates(map[string]any{"locked_at": now, "lease_expires_at": now.Add(ttl)}).Error
	})
}
func (r *MediaJobRepo) SetMediaLeaseResult(ctx context.Context, owner, id int32, token, key string) error {
	if key == "" {
		return leaseConflict()
	}
	var cancelled bool
	err := r.withLockedLease(ctx, owner, id, func(db *gorm.DB, m *Media, j *MediaProcessingJob, now time.Time) error {
		if m.PurgingAt != nil && validMediaLease(j, token, now) {
			cancelled = true
			return cancelPurgingLease(db, j)
		}
		if !validMediaLease(j, token, now) || m.DeletedAt != nil {
			return leaseConflict()
		}
		return db.Model(j).Updates(map[string]any{"result_key": key, "result_etag": "", "result_size_bytes": 0}).Error
	})
	if err != nil {
		return err
	}
	if cancelled {
		return leaseConflict()
	}
	return nil
}
func (r *MediaJobRepo) CompleteMediaLease(ctx context.Context, owner, id int32, token, etag string, size int64) error {
	if size <= 0 {
		return leaseConflict()
	}
	var cancelled bool
	err := r.withLockedLease(ctx, owner, id, func(db *gorm.DB, m *Media, j *MediaProcessingJob, now time.Time) error {
		if m.PurgingAt != nil && validMediaLease(j, token, now) {
			cancelled = true
			return cancelPurgingLease(db, j)
		}
		if !validMediaLease(j, token, now) || m.DeletedAt != nil || j.ResultKey == "" {
			return leaseConflict()
		}
		values := clearLease("success")
		values["result_etag"] = etag
		values["result_size_bytes"] = size
		values["last_error"] = ""
		if err := db.Model(j).Updates(values).Error; err != nil {
			return err
		}
		keyField := "thumbnail_key"
		if m.MediaType == "video" {
			keyField = "cover_key"
		}
		return db.Model(m).Updates(map[string]any{keyField: j.ResultKey, "processing_status": "ready", "processing_error": "", "processed_at": now}).Error
	})
	if err != nil {
		return err
	}
	if cancelled {
		return leaseConflict()
	}
	return nil
}
func finishFailedLease(db *gorm.DB, m *Media, j *MediaProcessingJob, now time.Time, cause string, retry bool) error {
	status := "failed"
	if m.PurgingAt != nil {
		status = biz.MediaJobStatusCancelled
	} else if retry && j.Attempts < j.MaxAttempts && m.DeletedAt != nil {
		status = biz.MediaJobStatusPausedDeleted
	} else if retry && j.Attempts < j.MaxAttempts {
		status = "retry_wait"
	}
	values := clearLease(status)
	values["last_error"] = cause
	if status == "retry_wait" {
		delay := time.Minute
		if j.Attempts > 1 {
			delay = 2 * time.Minute
		}
		values["next_run_at"] = now.Add(delay + time.Duration(rand.Int63n(int64(delay/5)+1)))
	}
	if err := db.Model(j).Updates(values).Error; err != nil {
		return err
	}
	if status == "failed" {
		return db.Model(m).Updates(map[string]any{"processing_status": "failed", "processing_error": cause}).Error
	}
	return nil
}
func (r *MediaJobRepo) FailMediaLease(ctx context.Context, owner, id int32, token, cause string, retry bool) error {
	return r.withLockedLease(ctx, owner, id, func(db *gorm.DB, m *Media, j *MediaProcessingJob, now time.Time) error {
		if !validMediaLease(j, token, now) {
			return leaseConflict()
		}
		if m.PurgingAt != nil {
			return cancelPurgingLease(db, j)
		}
		return finishFailedLease(db, m, j, now, cause, retry)
	})
}
func (r *MediaJobRepo) RecoverMediaLeases(ctx context.Context, owner int32) error {
	var ids []int32
	err := r.data.DB(ctx).WithContext(ctx).Table("media_processing_jobs AS j").Joins("JOIN media m ON m.id=j.media_id").Where("m.owner_id=? AND j.job_type=? AND j.status IN ?", owner, biz.MediaJobTypeProcessV2, []string{"running", "retry_wait", "pending"}).Where("(j.status = 'running' AND (j.lease_expires_at IS NULL OR j.lease_expires_at <= UTC_TIMESTAMP(3))) OR (j.status = 'retry_wait' AND (j.next_run_at IS NULL OR j.next_run_at <= UTC_TIMESTAMP(3))) OR (j.status IN ('pending','retry_wait') AND (j.attempts >= j.max_attempts OR m.deleted_at IS NOT NULL OR m.purging_at IS NOT NULL))").Order("j.id").Limit(100).Pluck("j.id", &ids).Error
	if err != nil {
		return err
	}
	for _, id := range ids {
		err = r.withLockedLease(ctx, owner, id, func(db *gorm.DB, m *Media, j *MediaProcessingJob, now time.Time) error {
			switch j.Status {
			case "running":
				if j.LeaseExpiresAt == nil {
					return fmt.Errorf("running job %d has no lease", j.ID)
				}
				if j.LeaseExpiresAt.After(now) {
					return nil
				}
				if m.PurgingAt != nil {
					return cancelPurgingLease(db, j)
				}
				if m.DeletedAt != nil && j.Attempts < j.MaxAttempts {
					return pauseDeletedMediaLease(db, j)
				}
				return finishFailedLease(db, m, j, now, "worker lease expired", true)
			case "retry_wait", "pending":
				if m.PurgingAt != nil {
					return cancelPurgingLease(db, j)
				}
				if j.Attempts >= j.MaxAttempts {
					return finishFailedLease(db, m, j, now, "attempt budget exhausted", false)
				}
				if m.DeletedAt != nil {
					return pauseDeletedMediaLease(db, j)
				}
				if j.Status == "retry_wait" {
					if j.NextRunAt == nil {
						return fmt.Errorf("retry job %d has no schedule", j.ID)
					}
					if !j.NextRunAt.After(now) {
						return db.Model(j).Updates(clearLease("pending")).Error
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *MediaJobRepo) GetMediaLease(ctx context.Context, owner, id int32) (*biz.MediaLease, error) {
	var model MediaProcessingJob
	err := mediaOwnedQuery(r.data.DB(ctx).WithContext(ctx), owner).Where("media_processing_jobs.id=? AND media_processing_jobs.job_type=?", id, biz.MediaJobTypeProcessV2).First(&model).Error
	if isNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	job, err := toBizMediaJob(&model)
	if err != nil {
		return nil, err
	}
	return &biz.MediaLease{MediaProcessingJob: *job, LeaseToken: model.LeaseToken, LeaseExpiresAt: model.LeaseExpiresAt, ResultKey: model.ResultKey, ResultETag: model.ResultETag, ResultSizeBytes: model.ResultSizeBytes}, nil
}
