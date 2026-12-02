package biz

import (
	"context"
	v1 "lifevault-service/api/all-pb-go/v1"
	"time"
)

type EventCover struct {
	EventID                int32
	LatestMediaID          int32
	LatestUploadedAt       time.Time
	LatestProcessingStatus string
	DisplayMediaID         int32
	DisplayMediaType       string
	DisplayUsage           string
}

type CoverRepo interface {
	ByEvents(context.Context, int32, []int32) (map[int32]*EventCover, error)
	ByPlans(context.Context, int32, []int32) (map[int32][]*EventCover, error)
}

func coverInfo(cover *EventCover) *v1.EventCoverInfo {
	if cover == nil {
		return nil
	}
	return &v1.EventCoverInfo{EventId: cover.EventID, LatestMediaId: cover.LatestMediaID,
		LatestUploadedAt: formatTime(cover.LatestUploadedAt), LatestProcessingStatus: cover.LatestProcessingStatus,
		DisplayMediaId: cover.DisplayMediaID, DisplayMediaType: cover.DisplayMediaType, DisplayUsage: cover.DisplayUsage}
}

func (uc *PlanUsecase) addCovers(ctx context.Context, owner int32, items []*v1.PlanInfo) error {
	if uc.covers == nil || len(items) == 0 {
		return nil
	}
	ids := make([]int32, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}
	covers, err := uc.covers.ByPlans(ctx, owner, ids)
	if err != nil {
		return err
	}
	for _, item := range items {
		for _, cover := range covers[item.Id] {
			item.Covers = append(item.Covers, coverInfo(cover))
		}
	}
	return nil
}

func (uc *EventUsecase) addCovers(ctx context.Context, owner int32, items []*v1.EventInfo) error {
	if uc.covers == nil || len(items) == 0 {
		return nil
	}
	ids := make([]int32, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}
	covers, err := uc.covers.ByEvents(ctx, owner, ids)
	if err != nil {
		return err
	}
	for _, item := range items {
		item.Cover = coverInfo(covers[item.Id])
	}
	return nil
}
