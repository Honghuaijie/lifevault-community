package data

import (
	"context"
	"time"

	"gorm.io/gorm/clause"
	"lifevault-service/internal/biz"
)

func (r *EventRepo) ListDueDeletedEvents(ctx context.Context, limit int) ([]*biz.Event, error) {
	if limit <= 0 {
		limit = 50
	}
	var models []*Event
	err := r.data.DB(ctx).WithContext(ctx).Unscoped().
		Where("deleted_at IS NOT NULL AND deleted_at <= UTC_TIMESTAMP(3) - INTERVAL 30 DAY AND NOT EXISTS (SELECT 1 FROM media WHERE media.event_id = events.id)").
		Order("deleted_at, id").Limit(limit).Find(&models).Error
	if err != nil {
		return nil, convertRepoError(err)
	}
	items := make([]*biz.Event, 0, len(models))
	for _, model := range models {
		item, err := toBizEvent(model)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *EventRepo) ListDueDeletedEventsPage(ctx context.Context, afterID int32, limit int) ([]*biz.Event, error) {
	if limit <= 0 {
		limit = 50
	}
	var models []*Event
	err := r.data.DB(ctx).WithContext(ctx).Unscoped().
		Where("id > ? AND deleted_at IS NOT NULL AND deleted_at <= UTC_TIMESTAMP(3) - INTERVAL 30 DAY AND NOT EXISTS (SELECT 1 FROM media WHERE media.event_id = events.id)", uint64(afterID)).
		Order("id ASC").Limit(limit).Find(&models).Error
	if err != nil {
		return nil, convertRepoError(err)
	}
	items := make([]*biz.Event, 0, len(models))
	for _, model := range models {
		item, err := toBizEvent(model)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// PurgeDueEvent rechecks age and child rows under the event lock. Its caller
// must purge media first; upload sessions are handled by PermanentlyDelete.
func (r *EventRepo) PurgeDueEvent(ctx context.Context, ownerID, id int32) error {
	return r.data.execInTx(ctx, func(txCtx context.Context) error {
		db := r.data.DB(txCtx).WithContext(txCtx)
		var event Event
		err := db.Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL AND deleted_at <= UTC_TIMESTAMP(3) - INTERVAL 30 DAY", uint64(id), uint64(ownerID)).
			First(&event).Error
		if isNotFound(err) {
			return nil
		}
		if err != nil {
			return convertRepoError(err)
		}
		var count int64
		if err := db.Unscoped().Model(&Media{}).Where("event_id = ?", event.ID).Count(&count).Error; err != nil {
			return convertRepoError(err)
		}
		if count > 0 {
			return nil
		}
		if err := r.PermanentlyDelete(txCtx, ownerID, id); err != nil {
			return err
		}
		return convertRepoError(db.Model(&Plan{}).Where("id = ? AND owner_id = ?", event.PlanID, uint64(ownerID)).Update("updated_at", time.Now().UTC()).Error)
	})
}
