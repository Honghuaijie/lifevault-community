package data

import (
	"context"
	"errors"
	"math"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm/clause"
)

type PlanRepo struct {
	data *Data
	log  *log.Helper
}

func NewPlanRepo(data *Data, logger log.Logger) biz.PlanRepo {
	return &PlanRepo{
		data: data,
		log:  log.NewHelper(logger),
	}
}

func (r *PlanRepo) Create(ctx context.Context, ownerID int32, plan *biz.Plan) (*biz.Plan, error) {
	model := &Plan{
		OwnerID:     uint64(ownerID),
		Name:        plan.Name,
		Description: plan.Description,
	}
	if err := r.data.DB(ctx).WithContext(ctx).Create(model).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return toBizPlan(model, 0)
}

func (r *PlanRepo) GetByID(ctx context.Context, ownerID int32, id int32) (*biz.Plan, error) {
	var model Plan
	err := r.data.DB(ctx).WithContext(ctx).
		Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
		First(&model).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, convertRepoError(err)
	}
	counts, err := r.countActiveEventsByPlanIDs(ctx, ownerID, []uint64{model.ID})
	if err != nil {
		return nil, err
	}
	return toBizPlan(&model, counts[model.ID])
}

func (r *PlanRepo) List(ctx context.Context, ownerID int32) ([]*biz.Plan, error) {
	var models []*Plan
	if err := applyPage(ctx, r.data.DB(ctx).WithContext(ctx).
		Where("owner_id = ?", uint64(ownerID)).
		Order("updated_at DESC, id DESC"), "updated_at", false).
		Find(&models).Error; err != nil {
		return nil, convertRepoError(err)
	}
	counts, err := r.countActiveEventsByPlanIDs(ctx, ownerID, collectPlanIDs(models))
	if err != nil {
		return nil, err
	}
	items := make([]*biz.Plan, 0, len(models))
	for _, model := range models {
		plan, err := toBizPlan(model, counts[model.ID])
		if err != nil {
			return nil, err
		}
		items = append(items, plan)
	}
	return items, nil
}

func (r *PlanRepo) Count(ctx context.Context, ownerID int32) (int64, error) {
	var count int64
	if err := r.data.DB(ctx).WithContext(ctx).Model(&Plan{}).
		Where("owner_id = ?", uint64(ownerID)).Count(&count).Error; err != nil {
		return 0, convertRepoError(err)
	}
	return count, nil
}

func (r *PlanRepo) Update(ctx context.Context, ownerID int32, plan *biz.Plan) (*biz.Plan, error) {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Plan{}).
		Where("id = ? AND owner_id = ?", uint64(plan.ID), uint64(ownerID)).
		Updates(map[string]interface{}{
			"name":        plan.Name,
			"description": plan.Description,
		})
	if result.Error != nil {
		return nil, convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return r.GetByID(ctx, ownerID, plan.ID)
}

func (r *PlanRepo) Touch(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
	result := r.data.DB(ctx).WithContext(ctx).
		Model(&Plan{}).
		Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
		Update("updated_at", touchedAt)
	if result.Error != nil {
		return convertRepoError(result.Error)
	}
	if result.RowsAffected == 0 {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	return nil
}

func (r *PlanRepo) Delete(ctx context.Context, ownerID int32, id int32) error {
	return r.data.execInTx(ctx, func(txCtx context.Context) error {
		db := r.data.DB(txCtx).WithContext(txCtx)

		var lockedPlan Plan
		err := db.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ?", uint64(id), uint64(ownerID)).
			First(&lockedPlan).Error
		if err != nil {
			if isNotFound(err) {
				return httpErrors.E(httpErrors.ErrNotFound)
			}
			return convertRepoError(err)
		}

		var count int64
		if err := db.
			Unscoped().
			Model(&Event{}).
			Where("owner_id = ? AND plan_id = ?", uint64(ownerID), uint64(id)).
			Count(&count).Error; err != nil {
			return convertRepoError(err)
		}
		if count > 0 {
			return httpErrors.E(httpErrors.ErrPlanNotEmpty)
		}

		result := db.Delete(&lockedPlan)
		if result.Error != nil {
			if isParentDeleteForeignKeyError(result.Error) {
				return httpErrors.E(httpErrors.ErrPlanNotEmpty)
			}
			return convertRepoError(result.Error)
		}
		if result.RowsAffected == 0 {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		return nil
	})
}

func isParentDeleteForeignKeyError(err error) bool {
	if err == nil {
		return false
	}
	var mysqlErr *mysqlDriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1451
}

func (r *PlanRepo) CountEvents(ctx context.Context, ownerID int32, id int32, includeDeleted bool) (int64, error) {
	query := r.data.DB(ctx).WithContext(ctx).Model(&Event{}).Where("owner_id = ? AND plan_id = ?", uint64(ownerID), uint64(id))
	if includeDeleted {
		query = query.Unscoped()
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, convertRepoError(err)
	}
	return count, nil
}

func toBizPlan(model *Plan, eventCount int32) (*biz.Plan, error) {
	if model == nil {
		return nil, nil
	}
	id, err := narrowUint64ToInt32(model.ID, "plan.id")
	if err != nil {
		return nil, err
	}
	ownerID, err := narrowUint64ToInt32(model.OwnerID, "plan.owner_id")
	if err != nil {
		return nil, err
	}
	return &biz.Plan{
		ID:          id,
		OwnerID:     ownerID,
		Name:        model.Name,
		Description: model.Description,
		EventCount:  eventCount,
		CreatedAt:   model.CreatedAt,
		UpdatedAt:   model.UpdatedAt,
	}, nil
}

func (r *PlanRepo) countActiveEventsByPlanIDs(ctx context.Context, ownerID int32, planIDs []uint64) (map[uint64]int32, error) {
	counts := make(map[uint64]int32, len(planIDs))
	if len(planIDs) == 0 {
		return counts, nil
	}

	type row struct {
		PlanID uint64
		Total  int64
	}
	rows := make([]row, 0, len(planIDs))
	if err := r.data.DB(ctx).WithContext(ctx).
		Model(&Event{}).
		Select("plan_id, COUNT(*) AS total").
		Where("owner_id = ? AND plan_id IN ? AND deleted_at IS NULL", uint64(ownerID), planIDs).
		Group("plan_id").
		Scan(&rows).Error; err != nil {
		return nil, convertRepoError(err)
	}
	for _, item := range rows {
		total, err := narrowInt64ToInt32(item.Total, "events.count")
		if err != nil {
			return nil, err
		}
		counts[item.PlanID] = total
	}
	return counts, nil
}

func narrowInt64ToInt32(value int64, field string) (int32, error) {
	if value > math.MaxInt32 {
		return 0, httpErrors.EWithMessage(httpErrors.ErrInternal, field+" exceeds int32 range")
	}
	if value < math.MinInt32 {
		return 0, httpErrors.EWithMessage(httpErrors.ErrInternal, field+" exceeds int32 range")
	}
	return int32(value), nil
}

func collectPlanIDs(models []*Plan) []uint64 {
	ids := make([]uint64, 0, len(models))
	for _, model := range models {
		ids = append(ids, model.ID)
	}
	return ids
}
