package data

import (
	"context"
	"lifevault-service/internal/biz"
)

type CoverRepo struct{ data *Data }

func NewCoverRepo(data *Data) biz.CoverRepo { return &CoverRepo{data: data} }
func (r *CoverRepo) ByEvents(ctx context.Context, ownerID int32, ids []int32) (map[int32]*biz.EventCover, error) {
	rows, err := r.query(ctx, ownerID, ids, false)
	if err != nil {
		return nil, err
	}
	result := make(map[int32]*biz.EventCover, len(rows))
	for _, row := range rows {
		cover := row.EventCover
		result[cover.EventID] = &cover
	}
	return result, nil
}
func (r *CoverRepo) ByPlans(ctx context.Context, ownerID int32, ids []int32) (map[int32][]*biz.EventCover, error) {
	rows, err := r.query(ctx, ownerID, ids, true)
	if err != nil {
		return nil, err
	}
	result := make(map[int32][]*biz.EventCover)
	for _, row := range rows {
		cover := row.EventCover
		result[row.PlanID] = append(result[row.PlanID], &cover)
	}
	for id, covers := range result {
		if len(covers) == 3 {
			result[id] = covers[:2]
		}
	}
	return result, nil
}

type coverRow struct {
	PlanID         int32
	biz.EventCover `gorm:"embedded"`
}

// Both paths execute one bounded-result query. Only internally selected SQL fragments are interpolated.
func (r *CoverRepo) query(ctx context.Context, ownerID int32, ids []int32, byPlan bool) ([]coverRow, error) {
	if len(ids) == 0 || ownerID <= 0 {
		return nil, nil
	}
	var rows []coverRow
	if err := r.data.DB(ctx).WithContext(ctx).Raw(coverQuery(byPlan), ownerID, ownerID, ownerID, ids).Scan(&rows).Error; err != nil {
		return nil, convertRepoError(err)
	}
	return rows, nil
}

func coverQuery(byPlan bool) string {
	filter := "e.id"
	limit := ""
	if byPlan {
		filter = "e.plan_id"
		limit = "WHERE plan_rank <= 4"
	}
	return `WITH candidates AS (
 SELECT e.plan_id, m.event_id, m.id, m.created_at, m.processing_status, m.media_type,
 CASE WHEN m.id = e.cover_media_id THEN 1 ELSE 0 END AS preferred,
 CASE WHEN m.processing_status = 'ready' AND
  ((m.media_type = 'image' AND m.thumbnail_key <> '') OR (m.media_type = 'video' AND m.cover_key <> ''))
  THEN 1 ELSE 0 END AS usable
 FROM media m JOIN events e ON e.id = m.event_id JOIN plans p ON p.id = e.plan_id
 WHERE m.owner_id = ? AND e.owner_id = ? AND p.owner_id = ? AND ` + filter + ` IN ?
  AND m.deleted_at IS NULL AND e.deleted_at IS NULL AND m.upload_status = 'confirmed'
 ), ranked AS (
 SELECT *, ROW_NUMBER() OVER (PARTITION BY event_id ORDER BY created_at DESC, id DESC) AS latest_rank,
 ROW_NUMBER() OVER (PARTITION BY event_id ORDER BY usable DESC, preferred DESC, created_at DESC, id DESC) AS display_rank
 FROM candidates
 ), covers AS (
 SELECT l.plan_id, l.event_id, l.id AS latest_media_id, l.created_at AS latest_uploaded_at,
 l.processing_status AS latest_processing_status, COALESCE(d.id,0) AS display_media_id,
 COALESCE(d.media_type,'') AS display_media_type,
 CASE WHEN d.media_type = 'image' THEN 'thumbnail' WHEN d.media_type = 'video' THEN 'cover' ELSE '' END AS display_usage
 FROM ranked l LEFT JOIN ranked d ON d.event_id=l.event_id AND d.display_rank=1 AND d.usable=1
 WHERE l.latest_rank=1
 ), mosaics AS (
 SELECT *, ROW_NUMBER() OVER (PARTITION BY plan_id ORDER BY latest_uploaded_at DESC, latest_media_id DESC, event_id DESC) AS plan_rank
 FROM covers
 ) SELECT plan_id,event_id,latest_media_id,latest_uploaded_at,latest_processing_status,
 display_media_id,display_media_type,display_usage FROM mosaics ` + limit + ` ORDER BY plan_id,plan_rank`
}
