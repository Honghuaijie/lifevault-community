package data

import (
	"context"
	"time"

	"lifevault-service/internal/biz"
)

// ListCleanupCandidates returns only grants that expired before the grace
// window. The grace period covers clock skew and in-flight STS writes.
func (r *MediaUploadSessionRepo) ListCleanupCandidates(ctx context.Context, limit int) ([]*biz.MediaUploadSession, error) {
	if limit <= 0 {
		limit = 50
	}
	var models []*MediaUploadSession
	err := r.data.DB(ctx).WithContext(ctx).
		Where("status IN ? AND expires_at < UTC_TIMESTAMP(3) - INTERVAL 5 MINUTE", []string{biz.MediaUploadSessionStatusIssued, biz.MediaUploadSessionStatusExpired, biz.MediaUploadSessionStatusCancelled}).
		Order("expires_at, id").Limit(limit).Find(&models).Error
	if err != nil {
		return nil, convertRepoError(err)
	}
	items := make([]*biz.MediaUploadSession, 0, len(models))
	for _, model := range models {
		item, err := toBizMediaUploadSession(model)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// ListCleanupCandidatesPage scans by the primary key so a failed cleanup
// remains retryable without occupying every later maintenance batch.
func (r *MediaUploadSessionRepo) ListCleanupCandidatesPage(ctx context.Context, afterID string, limit int) ([]*biz.MediaUploadSession, error) {
	if limit <= 0 {
		limit = 50
	}
	var models []*MediaUploadSession
	err := r.data.DB(ctx).WithContext(ctx).
		Where("id > ? AND status IN ? AND expires_at < UTC_TIMESTAMP(3) - INTERVAL 5 MINUTE", afterID, []string{biz.MediaUploadSessionStatusIssued, biz.MediaUploadSessionStatusExpired, biz.MediaUploadSessionStatusCancelled}).
		Order("id ASC").Limit(limit).Find(&models).Error
	if err != nil {
		return nil, convertRepoError(err)
	}
	items := make([]*biz.MediaUploadSession, 0, len(models))
	for _, model := range models {
		item, err := toBizMediaUploadSession(model)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// ExpireIssued makes an outstanding grant unconfirmable before COS deletion.
func (r *MediaUploadSessionRepo) ExpireIssued(ctx context.Context, id string) (bool, error) {
	result := r.data.DB(ctx).WithContext(ctx).Model(&MediaUploadSession{}).
		Where("id = ? AND status = ? AND expires_at < UTC_TIMESTAMP(3) - INTERVAL 5 MINUTE", id, biz.MediaUploadSessionStatusIssued).
		Updates(map[string]any{"status": biz.MediaUploadSessionStatusExpired, "updated_at": time.Now().UTC()})
	return result.RowsAffected > 0, convertRepoError(result.Error)
}

func (r *MediaUploadSessionRepo) IsObjectReferenced(ctx context.Context, key string) (bool, error) {
	var count int64
	err := r.data.DB(ctx).WithContext(ctx).Model(&Media{}).Where("original_key = ?", key).Count(&count).Error
	return count > 0, convertRepoError(err)
}

// DeleteCleaned uses the terminal state guard so a stale worker cannot remove
// a session that was confirmed concurrently.
func (r *MediaUploadSessionRepo) DeleteCleaned(ctx context.Context, id string) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Where("id = ? AND status IN ?", id, []string{biz.MediaUploadSessionStatusExpired, biz.MediaUploadSessionStatusCancelled}).
		Delete(&MediaUploadSession{})
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	return nil
}
