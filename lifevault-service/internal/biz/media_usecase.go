package biz

import (
	"context"
	"path"
	"strings"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/auth"
	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/paging"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
)

type MediaUsecase struct {
	events      EventRepo
	sessions    MediaUploadSessionRepo
	medias      MediaRepo
	jobs        MediaJobRepo
	tx          Transaction
	storage     storage.ObjectStorage
	storageConf *conf.Storage
	log         *log.Helper
}

type PrepareUploadInput struct {
	UploadID     string
	EventID      int32
	OriginalName string
	MimeType     string
	SizeBytes    int64
	Fingerprint  string
}

type ConfirmUploadInput struct {
	UploadID string
}

type mediaPurgeLeaseChecker interface {
	HasActiveMediaLease(context.Context, int32, int32) (bool, error)
}

type mediaPausedJobResumer interface {
	ResumePausedForRestore(context.Context, int32, int32, time.Time) error
}

type deletedMediaRowLocker interface {
	GetDeletedByIDForUpdate(context.Context, int32, int32) (*Media, error)
}

func getDeletedMediaForUpdate(ctx context.Context, repo MediaRepo, ownerID, id int32) (*Media, error) {
	if locker, ok := repo.(deletedMediaRowLocker); ok {
		return locker.GetDeletedByIDForUpdate(ctx, ownerID, id)
	}
	return repo.GetDeletedByID(ctx, ownerID, id)
}

func NewMediaUsecase(events EventRepo, sessions MediaUploadSessionRepo, medias MediaRepo, jobs MediaJobRepo, tx Transaction, storageBackend storage.ObjectStorage, storageConf *conf.Storage, logger log.Logger) *MediaUsecase {
	return &MediaUsecase{
		events:      events,
		sessions:    sessions,
		medias:      medias,
		jobs:        jobs,
		tx:          tx,
		storage:     storageBackend,
		storageConf: storageConf,
		log:         log.NewHelper(logger),
	}
}

func (uc *MediaUsecase) PrepareUpload(ctx context.Context, input *PrepareUploadInput) (*v1.PrepareUploadReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	if input == nil {
		return nil, invalidMediaError()
	}

	normalizedMime := strings.ToLower(strings.TrimSpace(input.MimeType))
	mediaType, _, safeName, err := ValidateMediaInput(input.OriginalName, normalizedMime, input.SizeBytes, input.Fingerprint)
	if err != nil {
		return nil, err
	}
	if err := uc.validateConfiguredMediaSize(mediaType, input.SizeBytes); err != nil {
		return nil, err
	}
	fingerprint, err := NormalizeMediaFingerprint(input.Fingerprint)
	if err != nil {
		return nil, err
	}

	event, err := uc.events.GetByID(ctx, ownerID, input.EventID)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}

	if input.UploadID != "" {
		return uc.resumeUpload(ctx, ownerID, input, normalizedMime, safeName, fingerprint)
	}

	if duplicate, err := uc.findMediaDuplicate(ctx, ownerID, input.EventID, fingerprint); err != nil {
		return nil, err
	} else if duplicate != nil {
		return &v1.PrepareUploadReply_Data{Duplicate: duplicateHint(duplicate)}, nil
	}

	uploadID := uuid.NewString()
	objectKey := buildMediaObjectKey(uc.storageConf, ownerID, input.EventID, uploadID, safeName)
	if objectKey == "" {
		return nil, invalidMediaError()
	}
	ttl := mediaUploadTTL(uc.storageConf)
	grant, err := uc.storage.IssueUploadGrant(ctx, objectKey, input.SizeBytes, normalizedMime, ttl)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	session := &MediaUploadSession{
		ID:           uploadID,
		OwnerID:      ownerID,
		EventID:      input.EventID,
		ObjectKey:    objectKey,
		OriginalName: safeName,
		MimeType:     normalizedMime,
		MediaType:    mediaType,
		SizeBytes:    input.SizeBytes,
		SHA256:       "",
		Fingerprint:  fingerprint,
		Status:       MediaUploadSessionStatusIssued,
		// Session retention is independent of the short-lived STS credential.
		ExpiresAt: now.Add(30 * 24 * time.Hour),
		CreatedAt: now,
		UpdatedAt: now,
	}
	created, err := uc.sessions.Create(ctx, session)
	if err != nil {
		return nil, err
	}
	if created != nil && created.ID != "" {
		session = created
	}

	return &v1.PrepareUploadReply_Data{
		UploadId:  session.ID,
		ObjectKey: session.ObjectKey,
		Credential: &v1.UploadCredentialInfo{
			TemporarySecretId:  grant.TemporarySecretID,
			TemporarySecretKey: grant.TemporarySecretKey,
			SessionToken:       grant.SessionToken,
			ExpiredAt:          formatTime(grant.ExpiredAt),
			Region:             grant.Region,
			Bucket:             grant.Bucket,
		},
	}, nil
}

func (uc *MediaUsecase) resumeUpload(ctx context.Context, ownerID int32, input *PrepareUploadInput, mime, name, fingerprint string) (*v1.PrepareUploadReply_Data, error) {
	session, err := uc.sessions.GetByID(ctx, ownerID, input.UploadID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.OwnerID != ownerID {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	if session.EventID != input.EventID || session.OriginalName != name || session.MimeType != mime || session.SizeBytes != input.SizeBytes || session.Fingerprint != fingerprint {
		return nil, invalidMediaError()
	}
	if session.Status == MediaUploadSessionStatusConfirmed {
		duplicate, err := uc.findMediaDuplicate(ctx, ownerID, input.EventID, fingerprint)
		if err != nil {
			return nil, err
		}
		if duplicate == nil {
			return nil, httpErrors.E(httpErrors.ErrNotFound)
		}
		return &v1.PrepareUploadReply_Data{UploadId: session.ID, ObjectKey: session.ObjectKey, Duplicate: duplicateHint(duplicate)}, nil
	}
	ttl := mediaUploadTTL(uc.storageConf)
	// Never renew a credential that could outlive the cleanup grace window.
	if session.Status != MediaUploadSessionStatusIssued || !session.ExpiresAt.After(time.Now().UTC().Add(ttl)) {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	head, err := uc.storage.HeadObject(ctx, session.ObjectKey)
	if err != nil && !isStorageNotFound(err) {
		return nil, err
	}
	if head != nil {
		if head.SizeBytes != session.SizeBytes || !strings.EqualFold(strings.TrimSpace(head.ContentType), mime) {
			return nil, invalidMediaError()
		}
		return &v1.PrepareUploadReply_Data{UploadId: session.ID, ObjectKey: session.ObjectKey, Uploaded: true}, nil
	}
	grant, err := uc.storage.IssueUploadGrant(ctx, session.ObjectKey, session.SizeBytes, mime, ttl)
	if err != nil {
		return nil, err
	}
	return &v1.PrepareUploadReply_Data{UploadId: session.ID, ObjectKey: session.ObjectKey, Credential: &v1.UploadCredentialInfo{
		TemporarySecretId: grant.TemporarySecretID, TemporarySecretKey: grant.TemporarySecretKey, SessionToken: grant.SessionToken,
		ExpiredAt: formatTime(grant.ExpiredAt), Region: grant.Region, Bucket: grant.Bucket,
	}}, nil
}

func (uc *MediaUsecase) ConfirmUpload(ctx context.Context, input *ConfirmUploadInput) (*v1.ConfirmUploadReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	if input == nil || strings.TrimSpace(input.UploadID) == "" {
		return nil, invalidMediaError()
	}

	session, err := uc.sessions.GetByID(ctx, ownerID, input.UploadID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	if session.Status != MediaUploadSessionStatusIssued && session.Status != MediaUploadSessionStatusConfirmed {
		return nil, httpErrors.E(httpErrors.ErrConflict)
	}

	if err := uc.validateConfiguredMediaSize(session.MediaType, session.SizeBytes); err != nil {
		return nil, err
	}
	head, err := uc.storage.HeadObject(ctx, session.ObjectKey)
	if err != nil {
		return nil, err
	}
	if head == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	if head.SizeBytes != session.SizeBytes || !strings.EqualFold(strings.TrimSpace(head.ContentType), session.MimeType) {
		return nil, invalidMediaError()
	}

	var created *Media
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		if uc.events != nil {
			activeEvent, err := getEventByIDForUpdate(txCtx, uc.events, ownerID, session.EventID)
			if err != nil {
				return err
			}
			if activeEvent == nil {
				deletedEvent, err := getDeletedEventByIDForUpdate(txCtx, uc.events, ownerID, session.EventID)
				if err != nil {
					return err
				}
				if deletedEvent != nil {
					return httpErrors.E(httpErrors.ErrConflict)
				}
				return httpErrors.E(httpErrors.ErrNotFound)
			}
		}
		existingSession, err := uc.sessions.GetByID(txCtx, ownerID, input.UploadID)
		if err != nil {
			return err
		}
		if existingSession == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}

		existing, err := uc.medias.FindByEventFingerprint(txCtx, ownerID, session.EventID, session.Fingerprint)
		if err != nil {
			return err
		}
		if existing != nil {
			created = existing
			return nil
		}

		extension := mediaExtensionFromName(session.OriginalName)
		if extension == "" {
			return invalidMediaError()
		}
		media := &Media{
			OwnerID:          ownerID,
			EventID:          session.EventID,
			OriginalName:     session.OriginalName,
			Extension:        extension,
			MimeType:         session.MimeType,
			MediaType:        session.MediaType,
			SizeBytes:        session.SizeBytes,
			SHA256:           "",
			Fingerprint:      session.Fingerprint,
			OriginalKey:      session.ObjectKey,
			UploadStatus:     MediaUploadStatusConfirmed,
			ProcessingStatus: MediaProcessingStatusPending,
		}
		createdMedia, err := uc.medias.Create(txCtx, media)
		if err != nil {
			if isDuplicateMediaCreateErr(err) {
				return err
			}
			return err
		}
		created = createdMedia
		if created == nil {
			created = media
		}

		if err := uc.createProcessingJobs(txCtx, ownerID, created); err != nil {
			return err
		}

		confirmedAt := time.Now().UTC()
		confirmedSession, err := uc.sessions.ConfirmIssued(txCtx, ownerID, input.UploadID, confirmedAt)
		if err != nil {
			return err
		}
		if confirmedSession != nil {
			session = confirmedSession
		}
		return nil
	})
	if err != nil {
		if isDuplicateMediaCreateErr(err) {
			existing, lookupErr := uc.medias.FindByEventFingerprint(ctx, ownerID, session.EventID, session.Fingerprint)
			if lookupErr != nil {
				return nil, lookupErr
			}
			if existing != nil {
				return &v1.ConfirmUploadReply_Data{Media: toMediaInfo(existing)}, nil
			}
		}
		return nil, err
	}
	return &v1.ConfirmUploadReply_Data{Media: toMediaInfo(created)}, nil
}

func (uc *MediaUsecase) ListMedia(ctx context.Context, eventID int32) (*v1.ListMediaReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	items, err := uc.medias.ListByEvent(ctx, ownerID, eventID, false)
	if err != nil {
		return nil, err
	}
	total, err := uc.medias.CountByEvent(ctx, ownerID, eventID, false)
	if err != nil {
		return nil, err
	}
	items, next := paging.Trim(ctx, items, func(media *Media) (time.Time, int32) { return media.CreatedAt, media.ID })
	replyItems := make([]*v1.MediaInfo, 0, len(items))
	for _, item := range items {
		replyItems = append(replyItems, toMediaInfo(item))
	}
	return &v1.ListMediaReply_Data{
		Items:         replyItems,
		Total:         int32(total),
		NextPageToken: next,
	}, nil
}

func (uc *MediaUsecase) GetMedia(ctx context.Context, id int32) (*v1.GetMediaReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	media, err := uc.medias.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if media == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	return &v1.GetMediaReply_Data{Media: toMediaInfo(media)}, nil
}

func (uc *MediaUsecase) CreateURL(ctx context.Context, id int32, usage string) (*v1.CreateURLReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	media, err := uc.medias.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if media == nil {
		media, err = uc.medias.GetDeletedByID(ctx, ownerID, id)
		if err != nil {
			return nil, err
		}
	}
	if media == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	objectKey, err := mediaObjectKeyForUsage(media, usage)
	if err != nil {
		return nil, err
	}
	if objectKey == "" {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	head, err := uc.storage.HeadObject(ctx, objectKey)
	if err != nil {
		if isStorageNotFound(err) {
			return nil, httpErrors.E(httpErrors.ErrNotFound)
		}
		return nil, httpErrors.E(httpErrors.ErrDependencyUnavailable)
	}
	if head == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	ttl := mediaURLTTL(uc.storageConf)
	presigned, err := uc.storage.PresignGet(ctx, objectKey, ttl)
	if err != nil {
		if isStorageNotFound(err) {
			return nil, httpErrors.E(httpErrors.ErrNotFound)
		}
		return nil, httpErrors.E(httpErrors.ErrDependencyUnavailable)
	}
	if presigned == nil {
		return nil, httpErrors.E(httpErrors.ErrDependencyUnavailable)
	}
	expiredAt := presigned.ExpiredAt
	if expiredAt.IsZero() {
		expiredAt = time.Now().UTC().Add(ttl)
	}
	return &v1.CreateURLReply_Data{
		Usage:     strings.ToLower(strings.TrimSpace(usage)),
		Url:       presigned.URL,
		ExpiredAt: formatTime(expiredAt),
	}, nil
}

func (uc *MediaUsecase) DeleteMedia(ctx context.Context, id int32) (*v1.DeleteMediaReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	var data *v1.DeleteMediaReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		media, err := uc.medias.GetByID(txCtx, ownerID, id)
		if err != nil {
			return err
		}
		if media == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		deletedAt := time.Now().UTC()
		purgeAt := deletedAt.Add(30 * 24 * time.Hour)
		deleted, err := uc.medias.SoftDelete(txCtx, ownerID, id, deletedAt, purgeAt)
		if err != nil {
			return err
		}
		data = &v1.DeleteMediaReply_Data{Media: toDeletedMediaInfo(deleted)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (uc *MediaUsecase) BatchDeleteMedia(ctx context.Context, ids []int32) (*v1.BatchDeleteMediaReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	ids, err = normalizeMediaIDs(ids)
	if err != nil {
		return nil, err
	}

	var data *v1.BatchDeleteMediaReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		deletedAt := time.Now().UTC()
		purgeAt := deletedAt.Add(30 * 24 * time.Hour)
		deleted, err := uc.medias.SoftDeleteBatch(txCtx, ownerID, ids, deletedAt, purgeAt)
		if err != nil {
			return err
		}
		if len(deleted) != len(ids) {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		items := make([]*v1.DeletedMediaInfo, 0, len(deleted))
		for _, item := range deleted {
			if item == nil {
				return httpErrors.E(httpErrors.ErrNotFound)
			}
			items = append(items, toDeletedMediaInfo(item))
		}
		data = &v1.BatchDeleteMediaReply_Data{Items: items, Total: int32(len(items))}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (uc *MediaUsecase) ListDeletedMedia(ctx context.Context, eventID int32) (*v1.ListDeletedMediaReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}
	items, err := uc.medias.ListByEvent(ctx, ownerID, eventID, true)
	if err != nil {
		return nil, err
	}
	total, err := uc.medias.CountDeletedByEvent(ctx, ownerID, eventID)
	if err != nil {
		return nil, err
	}
	items, next := paging.Trim(ctx, items, func(media *Media) (time.Time, int32) { return media.CreatedAt, media.ID })
	replyItems := make([]*v1.DeletedMediaInfo, 0, len(items))
	for _, item := range items {
		replyItems = append(replyItems, toDeletedMediaInfo(item))
	}
	return &v1.ListDeletedMediaReply_Data{
		Items:         replyItems,
		Total:         int32(total),
		NextPageToken: next,
	}, nil
}

func normalizeMediaIDs(ids []int32) ([]int32, error) {
	if len(ids) == 0 {
		return nil, httpErrors.EWithMessage(httpErrors.ErrMissingRequiredField, "ids 不能为空")
	}
	seen := make(map[int32]struct{}, len(ids))
	unique := make([]int32, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, httpErrors.E(httpErrors.ErrInvalidID)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique, nil
}

func (uc *MediaUsecase) RestoreMedia(ctx context.Context, id int32) (*v1.RestoreMediaReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	var data *v1.RestoreMediaReply_Data
	err = uc.tx.ExecTx(ctx, func(txCtx context.Context) error {
		deletedMedia, err := uc.medias.GetDeletedByID(txCtx, ownerID, id)
		if err != nil {
			return err
		}
		if deletedMedia == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		if deletedMedia.PurgingAt != nil {
			return httpErrors.E(httpErrors.ErrConflict)
		}
		if uc.events != nil {
			activeEvent, err := getEventByIDForUpdate(txCtx, uc.events, ownerID, deletedMedia.EventID)
			if err != nil {
				return err
			}
			if activeEvent == nil {
				deletedEvent, err := getDeletedEventByIDForUpdate(txCtx, uc.events, ownerID, deletedMedia.EventID)
				if err != nil {
					return err
				}
				if deletedEvent == nil {
					return httpErrors.E(httpErrors.ErrNotFound)
				}
				return httpErrors.EWithMessage(httpErrors.ErrConflict, "请先恢复所属事件，再恢复媒体")
			}
		}
		// Re-read after acquiring the event lock so event deletion and media
		// restoration follow the same event-first lock order.
		deletedMedia, err = getDeletedMediaForUpdate(txCtx, uc.medias, ownerID, id)
		if err != nil {
			return err
		}
		if deletedMedia == nil {
			return httpErrors.E(httpErrors.ErrNotFound)
		}
		if deletedMedia.PurgingAt != nil {
			return httpErrors.E(httpErrors.ErrConflict)
		}
		restored, err := uc.medias.Restore(txCtx, ownerID, id)
		if err != nil {
			return err
		}
		if resumer, ok := uc.jobs.(mediaPausedJobResumer); ok {
			if err := resumer.ResumePausedForRestore(txCtx, ownerID, id, time.Now().UTC()); err != nil {
				return err
			}
		}
		data = &v1.RestoreMediaReply_Data{Media: toMediaInfo(restored)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (uc *MediaUsecase) PermanentlyDeleteMedia(ctx context.Context, id int32) (*v1.PermanentlyDeleteMediaReply_Data, error) {
	ownerID, err := auth.RequireAccountID(ctx)
	if err != nil {
		return nil, err
	}

	active, err := uc.medias.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if active != nil {
		return nil, httpErrors.E(httpErrors.ErrConflict)
	}
	deletedMedia, err := uc.medias.GetDeletedByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if deletedMedia == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	deletedMedia, err = uc.medias.ClaimForPurge(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if deletedMedia == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	if leaseChecker, ok := uc.jobs.(mediaPurgeLeaseChecker); ok {
		active, err := leaseChecker.HasActiveMediaLease(ctx, ownerID, id)
		if err != nil {
			return nil, err
		}
		if active {
			return nil, httpErrors.EWithMessage(httpErrors.ErrConflict, "媒体处理任务仍在运行，请稍后重试永久删除")
		}
	}
	for _, key := range mediaObjectKeys(deletedMedia) {
		if key == "" {
			continue
		}
		if err := uc.storage.DeleteObject(ctx, key); err != nil && !isStorageNotFound(err) {
			return nil, httpErrors.E(httpErrors.ErrDependencyUnavailable)
		}
	}
	if err := storage.DeleteMediaDerivatives(ctx, uc.storage, deletedMedia.OriginalKey); err != nil {
		return nil, httpErrors.E(httpErrors.ErrDependencyUnavailable)
	}
	if err := uc.medias.PermanentlyDelete(ctx, ownerID, id); err != nil {
		return nil, err
	}
	return &v1.PermanentlyDeleteMediaReply_Data{Id: id}, nil
}

func (uc *MediaUsecase) RetryProcessing(ctx context.Context, id int32) (*v1.RetryProcessingReply_Data, error) {
	if _, err := auth.RequireAccountID(ctx); err != nil {
		return nil, err
	}
	return nil, httpErrors.EWithMessage(httpErrors.ErrConflict, "本阶段不支持手动重试封面处理")
}

func (uc *MediaUsecase) findMediaDuplicate(ctx context.Context, ownerID int32, eventID int32, fingerprint string) (*Media, error) {
	return uc.medias.FindByEventFingerprint(ctx, ownerID, eventID, fingerprint)
}

func (uc *MediaUsecase) createProcessingJobs(ctx context.Context, ownerID int32, media *Media) error {
	if media == nil {
		return nil
	}
	_, err := uc.jobs.CreateIfAbsent(ctx, ownerID, &MediaProcessingJob{MediaID: media.ID, JobType: MediaJobTypeProcessV2, Status: MediaJobStatusPending, MaxAttempts: 3})
	return err
}
func mediaJobTypes(mediaType string) []string { return []string{MediaJobTypeProcessV2} }

func toMediaInfo(media *Media) *v1.MediaInfo {
	if media == nil {
		return nil
	}
	return &v1.MediaInfo{
		Id:               media.ID,
		EventId:          media.EventID,
		MediaType:        media.MediaType,
		UploadStatus:     media.UploadStatus,
		ProcessingStatus: media.ProcessingStatus,
		OriginalName:     media.OriginalName,
		MimeType:         media.MimeType,
		SizeBytes:        media.SizeBytes,
		Sha256:           media.SHA256,
		Fingerprint:      media.Fingerprint,

		ProcessingError: media.ProcessingError,
		ProcessedAt:     formatTimePtr(media.ProcessedAt),
		CreatedAt:       formatTime(media.CreatedAt),
		UpdatedAt:       formatTime(media.UpdatedAt),
	}
}

func duplicateHint(media *Media) *v1.DuplicateMediaHint {
	if media == nil {
		return nil
	}
	return &v1.DuplicateMediaHint{
		MediaId: media.ID,
		Status:  media.UploadStatus,
		Deleted: media.DeletedAt != nil,
	}
}

func mediaExtensionFromName(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if ext == "" {
		return ""
	}
	return ext
}

func buildMediaObjectKey(storageConf *conf.Storage, ownerID int32, eventID int32, uploadID, safeName string) string {
	prefix := ""
	if storageConf != nil && storageConf.GetCos() != nil {
		prefix = storageConf.GetCos().GetObjectPrefix()
	}
	return storage.BuildObjectKey(prefix, uint64(ownerID), uint64(eventID), uploadID, safeName)
}

func mediaUploadTTL(storageConf *conf.Storage) time.Duration {
	if storageConf != nil && storageConf.GetCos() != nil && storageConf.GetCos().GetUploadTtl() != nil {
		ttl := storageConf.GetCos().GetUploadTtl().AsDuration()
		if ttl > 0 {
			return ttl
		}
	}
	return 15 * time.Minute
}

func grantExpiryOrNow(grant *storage.UploadGrant, now time.Time, ttl time.Duration) time.Time {
	if grant != nil && !grant.ExpiredAt.IsZero() {
		return grant.ExpiredAt
	}
	if ttl > 0 {
		return now.Add(ttl)
	}
	return now.Add(15 * time.Minute)
}

func formatTimePtr(value *time.Time) string {
	if value == nil {
		return ""
	}
	return formatTime(*value)
}

func isDuplicateMediaCreateErr(err error) bool {
	if err == nil {
		return false
	}
	httpErr := httpErrors.FromError(err)
	return httpErr != nil && httpErr.Code == httpErrors.ErrDuplicate.Code
}

func toDeletedMediaInfo(media *Media) *v1.DeletedMediaInfo {
	if media == nil {
		return nil
	}
	return &v1.DeletedMediaInfo{
		Id:               media.ID,
		EventId:          media.EventID,
		MediaType:        media.MediaType,
		UploadStatus:     media.UploadStatus,
		ProcessingStatus: media.ProcessingStatus,
		OriginalName:     media.OriginalName,
		MimeType:         media.MimeType,
		SizeBytes:        media.SizeBytes,
		Sha256:           media.SHA256,
		Fingerprint:      media.Fingerprint,

		ProcessingError: media.ProcessingError,
		ProcessedAt:     formatTimePtr(media.ProcessedAt),
		CreatedAt:       formatTime(media.CreatedAt),
		UpdatedAt:       formatTime(media.UpdatedAt),
		DeletedAt:       formatTimePtr(media.DeletedAt),
		PurgeAt:         formatTimePtr(media.PurgeAt),
	}
}

func mediaObjectKeys(media *Media) []string {
	if media == nil {
		return nil
	}
	return []string{
		media.OriginalKey,
		media.PreviewKey,
		media.ThumbnailKey,
		media.CoverKey,
	}
}

func mediaRetryJobTypes(media *Media) []string {
	if media == nil {
		return nil
	}
	switch media.MediaType {
	case MediaTypeVideo:
		jobTypes := make([]string, 0, 2)
		if media.PreviewKey == "" {
			jobTypes = append(jobTypes, MediaJobTypeVideoPreview)
		}
		if media.CoverKey == "" {
			jobTypes = append(jobTypes, MediaJobTypeVideoCover)
		}
		return jobTypes
	default:
		jobTypes := make([]string, 0, 2)
		if media.ThumbnailKey == "" {
			jobTypes = append(jobTypes, MediaJobTypeImageThumbnail)
		}
		if media.PreviewKey == "" {
			jobTypes = append(jobTypes, MediaJobTypeImagePreview)
		}
		return jobTypes
	}
}

func mediaObjectKeyForUsage(media *Media, usage string) (string, error) {
	if media == nil {
		return "", httpErrors.E(httpErrors.ErrNotFound)
	}
	switch strings.ToLower(strings.TrimSpace(usage)) {
	case "original":
		return media.OriginalKey, nil
	case "preview":
		return "", invalidMediaError()
	case "thumbnail":
		if media.MediaType != MediaTypeImage || media.ProcessingStatus != MediaProcessingStatusReady {
			return "", httpErrors.E(httpErrors.ErrNotFound)
		}
		return media.ThumbnailKey, nil
	case "cover":
		if media.MediaType != MediaTypeVideo || media.ProcessingStatus != MediaProcessingStatusReady {
			return "", httpErrors.E(httpErrors.ErrNotFound)
		}
		return media.CoverKey, nil
	default:
		return "", invalidMediaError()
	}
}

func mediaURLTTL(storageConf *conf.Storage) time.Duration {
	if storageConf != nil && storageConf.GetCos() != nil && storageConf.GetCos().GetUrlTtl() != nil {
		ttl := storageConf.GetCos().GetUrlTtl().AsDuration()
		if ttl > 0 {
			return ttl
		}
	}
	return 15 * time.Minute
}

func isStorageNotFound(err error) bool {
	if err == nil {
		return false
	}
	httpErr := httpErrors.FromError(err)
	return httpErr != nil && httpErr.Code == httpErrors.ErrNotFound.Code
}

// Existing hard maxima remain a safety ceiling; deployment may choose a lower limit.
func (uc *MediaUsecase) validateConfiguredMediaSize(kind string, size int64) error {
	cfg := uc.storageConf.GetCos()
	if cfg == nil {
		return nil
	}
	limit := cfg.MaxImageBytes
	if kind == MediaTypeVideo {
		limit = cfg.MaxVideoBytes
	}
	if limit > 0 && size > limit {
		return invalidMediaError()
	}
	return nil
}
