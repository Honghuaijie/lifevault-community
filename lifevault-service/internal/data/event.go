package data

import (
	"context"
	"strings"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type EventRepo struct {
	data *Data
	log  *log.Helper
}

func NewEventRepo(data *Data, logger log.Logger) biz.EventRepo {
	return &EventRepo{
		data: data,
		log:  log.NewHelper(logger),
	}
}

func (r *EventRepo) Create(ctx context.Context, ownerID int32, event *biz.Event) (*biz.Event, error) {
	model := &Event{
		OwnerID:   uint64(ownerID),
		PlanID:    uint64(event.PlanID),
		Name:      event.Name,
		EventDate: normalizeEventDate(event.EventDate),
		Location:  event.Location,
		NoteJSON:  normalizeEventNoteJSON(event.NoteJSON),
	}
	if err := r.data.DB(ctx).WithContext(ctx).Create(model).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizEvent(model)
}

func (r *EventRepo) GetByID(ctx context.Context, ownerID int32, id int32) (*biz.Event, error) {
	var model Event
	err := r.data.DB(ctx).WithContext(ctx).
		Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizEvent(&model)
}

// GetByIDForUpdate must run inside the caller's transaction. Event lifecycle
// operations lock the event before its media and upload sessions.
func (r *EventRepo) GetByIDForUpdate(ctx context.Context, ownerID int32, id int32) (*biz.Event, error) {
	var model Event
	err := r.data.DB(ctx).WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizEvent(&model)
}

func (r *EventRepo) GetDeletedByID(ctx context.Context, ownerID int32, id int32) (*biz.Event, error) {
	var model Event
	err := r.data.DB(ctx).WithContext(ctx).
		Unscoped().
		Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizEvent(&model)
}

// GetDeletedByIDForUpdate is the deleted-event counterpart to GetByIDForUpdate.
func (r *EventRepo) GetDeletedByIDForUpdate(ctx context.Context, ownerID int32, id int32) (*biz.Event, error) {
	var model Event
	err := r.data.DB(ctx).WithContext(ctx).
		Unscoped().
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	return toBizEvent(&model)
}

func (r *EventRepo) ListByPlan(ctx context.Context, ownerID int32, planID int32) ([]*biz.Event, error) {
	var models []*Event
	if err := applyPage(ctx, r.data.DB(ctx).WithContext(ctx).
		Where("owner_id = ? AND plan_id = ?", uint64(ownerID), uint64(planID)).
		Order("event_date DESC, id DESC"), "event_date", false).
		Find(&models).Error; err != nil {
		return nil, convertRepoError(err)
	}
	items := make([]*biz.Event, 0, len(models))
	for _, model := range models {
		event, err := toBizEvent(model)
		if err != nil {
			return nil, err
		}
		items = append(items, event)
	}
	return items, nil
}

func (r *EventRepo) ListDeleted(ctx context.Context, ownerID int32) ([]*biz.Event, error) {
	var models []*Event
	if err := applyPage(ctx, r.data.DB(ctx).WithContext(ctx).
		Unscoped().
		Where("owner_id = ? AND deleted_at IS NOT NULL", uint64(ownerID)).
		Order("deleted_at DESC, id DESC"), "deleted_at", false).
		Find(&models).Error; err != nil {
		return nil, convertRepoError(err)
	}
	items := make([]*biz.Event, 0, len(models))
	for _, model := range models {
		event, err := toBizEvent(model)
		if err != nil {
			return nil, err
		}
		items = append(items, event)
	}
	return items, nil
}

func (r *EventRepo) CountDeleted(ctx context.Context, ownerID int32) (int64, error) {
	var count int64
	if err := r.data.DB(ctx).WithContext(ctx).Unscoped().Model(&Event{}).
		Where("owner_id = ? AND deleted_at IS NOT NULL", uint64(ownerID)).Count(&count).Error; err != nil {
		return 0, convertRepoError(err)
	}
	return count, nil
}

func (r *EventRepo) Update(ctx context.Context, ownerID int32, event *biz.Event) (*biz.Event, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Event{}).
		Where("id = ? AND owner_id = ?", uint64(event.ID), uint64(ownerID)).
		Updates(map[string]interface{}{
			"name":       event.Name,
			"event_date": normalizeEventDate(event.EventDate),
			"location":   event.Location,
			"note_json":  normalizeEventNoteJSON(event.NoteJSON),
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return r.GetByID(ctx, ownerID, event.ID)
}

// SetCover 仅写入封面偏好，避免旧的元数据快照覆盖并发编辑。
func (r *EventRepo) SetCover(ctx context.Context, ownerID, id, mediaID int32) (*biz.Event, error) {
	result := r.data.DB(ctx).WithContext(ctx).Model(&Event{}).
		Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
		Update("cover_media_id", uint64(mediaID))
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	// MySQL 对重复设置可能返回 0 affected rows；仍由 owner 作用域查询确认存在。
	event, err := r.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return event, nil
}

func (r *EventRepo) Move(ctx context.Context, ownerID int32, id int32, targetPlanID int32) (*biz.Event, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Event{}).
		Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
		Update("plan_id", uint64(targetPlanID))
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return r.GetByID(ctx, ownerID, id)
}

func (r *EventRepo) SoftDelete(ctx context.Context, ownerID int32, id int32, deletedAt time.Time) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Event{}).
		Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
		Update("deleted_at", deletedAt)
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	return nil
}

func (r *EventRepo) Restore(ctx context.Context, ownerID int32, id int32) (*biz.Event, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Unscoped().
		Model(&Event{}).
		Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL", uint64(id), uint64(ownerID)).
		Update("deleted_at", nil)
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return r.GetByID(ctx, ownerID, id)
}

func (r *EventRepo) PermanentlyDelete(ctx context.Context, ownerID int32, id int32) error {
	return r.data.execInTx(ctx, func(txCtx context.Context) error {
		db := r.data.DB(txCtx).WithContext(txCtx)
		lockedEvent, err := r.GetDeletedByIDForUpdate(txCtx, ownerID, id)
		if err != nil {
			return err
		}
		if lockedEvent == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		// Confirmed sessions belong to media rows that have already been purged;
		// pending sessions keep their object key so a cleanup job can remove them.
		if err := db.Where("event_id = ? AND status = ?", uint64(id), biz.MediaUploadSessionStatusConfirmed).
			Delete(&MediaUploadSession{}).Error; err != nil {
			return convertRepoError(err)
		}
		if err := db.Model(&MediaUploadSession{}).
			Where("event_id = ?", uint64(id)).
			Updates(map[string]any{
				"event_id": nil,
				"status":   biz.MediaUploadSessionStatusCancelled,
			}).Error; err != nil {
			return convertRepoError(err)
		}
		result := db.Unscoped().
			Where("id = ? AND owner_id = ? AND deleted_at IS NOT NULL", uint64(id), uint64(ownerID)).
			Delete(&Event{})
		if result.Error != nil {
			return convertRepoError(result.Error)
		}
		if result.RowsAffected == 0 {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		return nil
	})
}

func toBizEvent(model *Event) (*biz.Event, error) {
	if model == nil {
		return nil, nil
	}
	id, err := narrowUint64ToInt32(model.ID, "event.id")
	if err != nil {
		return nil, err
	}
	ownerID, err := narrowUint64ToInt32(model.OwnerID, "event.owner_id")
	if err != nil {
		return nil, err
	}
	planID, err := narrowUint64ToInt32(model.PlanID, "event.plan_id")
	if err != nil {
		return nil, err
	}
	coverMediaID, err := narrowUint64ToInt32(model.CoverMediaID, "event.cover_media_id")
	if err != nil {
		return nil, err
	}
	return &biz.Event{
		CoverMediaID: coverMediaID,
		ID:           id,
		OwnerID:      ownerID,
		PlanID:       planID,
		Name:         model.Name,
		// MySQL DATE 读出时会带连接时区，这里统一压平成 UTC 的日期语义，避免上层格式化时前后漂移一天。
		EventDate: normalizeEventDate(model.EventDate),
		Location:  model.Location,
		NoteJSON:  string(model.NoteJSON),
		DeletedAt: deletedAtPtr(model.DeletedAt),
		CreatedAt: model.CreatedAt,
		UpdatedAt: model.UpdatedAt,
	}, nil
}

func normalizeEventDate(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func normalizeEventNoteJSON(value string) []byte {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return []byte(value)
}

func deletedAtPtr(value gorm.DeletedAt) *time.Time {
	if !value.Valid {
		return nil
	}
	deletedAt := value.Time
	return &deletedAt
}
