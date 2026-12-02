package biz

import (
	"context"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/auth"
	httpErrors "lifevault-service/internal/errors"
)

type mediaCoverRowLocker interface {
	GetByIDForUpdate(context.Context, int32, int32) (*Media, error)
}

func (uc *EventUsecase) SetEventCover(ctx context.Context, id, mediaID int32) (*v1.SetEventCoverReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	if id <= 0 || mediaID < 0 {
		return nil, httpErrors.E(httpErrors.ErrInvalidID)
	}
	var info *v1.EventInfo
	// 先锁事件再锁媒体，与事件删除/上传保持一致；整个校验和写入使用同一事务。
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		event, err := getEventByIDForUpdate(txCtx, uc.events, ownerID, id)
		if err != nil {
			return err
		}
		if event == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		if mediaID != 0 {
			if uc.media == nil {
				return httpErrors.E(httpErrors.ErrNotFound)
			}
			var media *Media
			if locker, ok := uc.media.(mediaCoverRowLocker); ok {
				media, err = locker.GetByIDForUpdate(txCtx, ownerID, mediaID)
			} else {
				media, err = uc.media.GetByID(txCtx, ownerID, mediaID)
			}
			if err != nil {
				return err
			}
			if media == nil || media.OwnerID != ownerID || media.EventID != id || media.DeletedAt != nil || media.PurgingAt != nil {
				return httpErrors.E(httpErrors.ErrNotFound)
			}
			usable := media.ProcessingStatus == MediaProcessingStatusReady && media.UploadStatus == MediaUploadStatusConfirmed &&
				((media.MediaType == "image" && media.ThumbnailKey != "") || (media.MediaType == "video" && media.CoverKey != ""))
			if !usable {
				return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "媒体尚无可用封面")
			}
		}
		updated, err := uc.events.SetCover(txCtx, ownerID, id, mediaID)
		if err != nil {
			return err
		}
		if err := uc.plans.Touch(txCtx, ownerID, event.PlanID, time.Now().UTC()); err != nil {
			return err
		}
		info = toEventInfo(updated)
		return uc.addCovers(txCtx, ownerID, []*v1.EventInfo{info})
	})
	if err != nil {
		return nil, err
	}
	return &v1.SetEventCoverReply_Data{Event: info}, nil
}
