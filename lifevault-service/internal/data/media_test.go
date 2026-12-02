package data

import (
	"context"
	"io"
	"math"
	"testing"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
)

type mediaTestRepos struct {
	data         *Data
	planRepo     *PlanRepo
	eventRepo    *EventRepo
	sessionRepo  *MediaUploadSessionRepo
	mediaRepo    *MediaRepo
	mediaJobRepo *MediaJobRepo
}

func TestMediaAutoMigrateCreatesTablesIndexesAndConstraint(t *testing.T) {
	repos := newMediaTestRepos(t)

	if !repos.data.db.Migrator().HasTable(&MediaUploadSession{}) {
		t.Fatal("expected media_upload_sessions table to exist after AutoMigrate")
	}
	if !repos.data.db.Migrator().HasTable(&Media{}) {
		t.Fatal("expected media table to exist after AutoMigrate")
	}
	if !repos.data.db.Migrator().HasTable(&MediaProcessingJob{}) {
		t.Fatal("expected media_processing_jobs table to exist after AutoMigrate")
	}
	if !repos.data.db.Migrator().HasIndex(&MediaUploadSession{}, "idx_media_upload_sessions_owner_event_status_expires") {
		t.Fatal("expected media upload session owner-event-status-expires index to exist")
	}
	if !repos.data.db.Migrator().HasIndex(&Media{}, "idx_media_event_fingerprint") {
		t.Fatal("expected media event fingerprint unique index to exist")
	}
	if !repos.data.db.Migrator().HasIndex(&Media{}, "idx_media_owner_processing_purge") {
		t.Fatal("expected media owner-processing-purge index to exist")
	}
	if !repos.data.db.Migrator().HasIndex(&Media{}, "idx_media_owner_deleted") {
		t.Fatal("expected media owner-deleted index to exist")
	}
	if !repos.data.db.Migrator().HasIndex(&MediaProcessingJob{}, "idx_media_processing_jobs_media_job_type") {
		t.Fatal("expected media processing job unique index to exist")
	}
	if !repos.data.db.Migrator().HasConstraint(&Media{}, "Event") {
		t.Fatal("expected media.event_id foreign key constraint to exist after AutoMigrate")
	}
}

func TestMediaUploadSessionRepoScopesOwnerAndConfirmsIssuedOnly(t *testing.T) {
	repos := newMediaTestRepos(t)
	event := createMediaTestEvent(t, repos, 7, "Owner 7")
	otherEvent := createMediaTestEvent(t, repos, 8, "Owner 8")

	issued := createMediaUploadSessionRecord(t, repos.sessionRepo, 7, event.ID, "upload-issued", biz.MediaUploadSessionStatusIssued, time.Now().UTC().Add(10*time.Minute))
	_ = createMediaUploadSessionRecord(t, repos.sessionRepo, 8, otherEvent.ID, "upload-other", biz.MediaUploadSessionStatusIssued, time.Now().UTC().Add(10*time.Minute))

	got, err := repos.sessionRepo.GetByID(context.Background(), 7, issued.ID)
	if err != nil {
		t.Fatalf("get upload session: %v", err)
	}
	if got == nil || got.OwnerID != 7 || got.ID != issued.ID {
		t.Fatalf("unexpected upload session: %+v", got)
	}

	crossOwner, err := repos.sessionRepo.GetByID(context.Background(), 8, issued.ID)
	if err != nil {
		t.Fatalf("cross-owner upload session lookup: %v", err)
	}
	if crossOwner != nil {
		t.Fatalf("expected cross-owner upload session lookup to be filtered out, got %+v", crossOwner)
	}

	confirmedAt := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	confirmed, err := repos.sessionRepo.ConfirmIssued(context.Background(), 7, issued.ID, confirmedAt)
	if err != nil {
		t.Fatalf("confirm issued upload session: %v", err)
	}
	if confirmed == nil || confirmed.Status != biz.MediaUploadSessionStatusConfirmed || confirmed.ConfirmedAt == nil {
		t.Fatalf("unexpected confirmed upload session: %+v", confirmed)
	}

	repeat, err := repos.sessionRepo.ConfirmIssued(context.Background(), 7, issued.ID, confirmedAt.Add(time.Minute))
	if repeat != nil {
		t.Fatalf("expected nil repeat confirm result, got %+v", repeat)
	}
	httpErr := httpErrors.FromError(err)
	if httpErr == nil || httpErr.Code != httpErrors.ErrConflict.Code {
		t.Fatalf("expected ErrConflict for repeat confirm, got %+v", err)
	}
}

func TestMediaRepoCreateScopesOwnerAndEnforcesEventFingerprintUniqueness(t *testing.T) {
	repos := newMediaTestRepos(t)
	event := createMediaTestEvent(t, repos, 7, "Owner 7")
	otherEvent := createMediaTestEvent(t, repos, 7, "Owner 7 other event")
	otherOwnerEvent := createMediaTestEvent(t, repos, 8, "Owner 8")

	first := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "same-fingerprint", nil, nil)

	got, err := repos.mediaRepo.GetByID(context.Background(), 7, first.ID)
	if err != nil {
		t.Fatalf("get media: %v", err)
	}
	if got == nil || got.ID != first.ID || got.OwnerID != 7 {
		t.Fatalf("unexpected media record: %+v", got)
	}

	crossOwner, err := repos.mediaRepo.GetByID(context.Background(), 8, first.ID)
	if err != nil {
		t.Fatalf("cross-owner media lookup: %v", err)
	}
	if crossOwner != nil {
		t.Fatalf("expected cross-owner media lookup to be filtered out, got %+v", crossOwner)
	}

	if _, err := repos.mediaRepo.Create(context.Background(), &biz.Media{
		OwnerID:          7,
		EventID:          event.ID,
		OriginalName:     "duplicate.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        biz.MediaTypeImage,
		SizeBytes:        128,
		SHA256:           "same-sha",
		Fingerprint:      "same-fingerprint",
		OriginalKey:      "lifevault/dev/accounts/7/events/1/upload-dup/original/duplicate.jpg",
		UploadStatus:     biz.MediaUploadStatusConfirmed,
		ProcessingStatus: biz.MediaProcessingStatusPending,
	}); err == nil {
		t.Fatal("expected duplicate media create to fail")
	} else if httpErr := httpErrors.FromError(err); httpErr == nil || httpErr.Code != httpErrors.ErrDuplicate.Code {
		t.Fatalf("expected ErrDuplicate for same event fingerprint, got %+v", err)
	}

	if _, err := repos.mediaRepo.Create(context.Background(), &biz.Media{
		OwnerID:          7,
		EventID:          otherEvent.ID,
		OriginalName:     "same-sha-different-event.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        biz.MediaTypeImage,
		SizeBytes:        128,
		SHA256:           "same-sha",
		Fingerprint:      "same-fingerprint",
		OriginalKey:      "lifevault/dev/accounts/7/events/2/upload-ok/original/duplicate.jpg",
		UploadStatus:     biz.MediaUploadStatusConfirmed,
		ProcessingStatus: biz.MediaProcessingStatusPending,
	}); err != nil {
		t.Fatalf("expected same fingerprint in different event to succeed, got %v", err)
	}

	if _, err := repos.mediaRepo.Create(context.Background(), &biz.Media{
		OwnerID:          8,
		EventID:          otherOwnerEvent.ID,
		OriginalName:     "same-sha-different-owner.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        biz.MediaTypeImage,
		SizeBytes:        128,
		SHA256:           "same-sha-owner-8",
		Fingerprint:      "same-fingerprint",
		OriginalKey:      "lifevault/dev/accounts/8/events/3/upload-ok/original/duplicate.jpg",
		UploadStatus:     biz.MediaUploadStatusConfirmed,
		ProcessingStatus: biz.MediaProcessingStatusPending,
	}); err != nil {
		t.Fatalf("expected other owner media create to succeed, got %v", err)
	}

	duplicate, err := repos.mediaRepo.FindByEventFingerprint(context.Background(), 7, event.ID, "same-fingerprint")
	if err != nil {
		t.Fatalf("find media by event fingerprint: %v", err)
	}
	if duplicate == nil || duplicate.ID != first.ID {
		t.Fatalf("unexpected duplicate lookup result: %+v", duplicate)
	}
}

func TestMediaRepoSoftDeleteRestoreAndListPurgeDue(t *testing.T) {
	repos := newMediaTestRepos(t)
	event := createMediaTestEvent(t, repos, 7, "Owner 7")
	otherEvent := createMediaTestEvent(t, repos, 7, "Owner 7 later")

	earlyDeletedAt := time.Date(2026, 9, 4, 8, 0, 0, 0, time.UTC)
	lateDeletedAt := earlyDeletedAt.Add(2 * time.Hour)
	first := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "purge-1", nil, nil)
	second := createMediaRecord(t, repos.mediaRepo, 7, otherEvent.ID, "purge-2", nil, nil)

	deletedFirst, err := repos.mediaRepo.SoftDelete(context.Background(), 7, first.ID, earlyDeletedAt, earlyDeletedAt.Add(30*24*time.Hour))
	if err != nil {
		t.Fatalf("soft delete first media: %v", err)
	}
	if deletedFirst.DeletedAt == nil || deletedFirst.PurgeAt == nil {
		t.Fatalf("expected deleted media to carry recycle timestamps, got %+v", deletedFirst)
	}

	if _, err := repos.mediaRepo.SoftDelete(context.Background(), 7, second.ID, lateDeletedAt, lateDeletedAt.Add(30*24*time.Hour)); err != nil {
		t.Fatalf("soft delete second media: %v", err)
	}

	activeCount, err := repos.mediaRepo.CountByEvent(context.Background(), 7, event.ID, false)
	if err != nil {
		t.Fatalf("count active event media: %v", err)
	}
	if activeCount != 0 {
		t.Fatalf("expected active media count 0 after delete, got %d", activeCount)
	}

	allCount, err := repos.mediaRepo.CountByEvent(context.Background(), 7, event.ID, true)
	if err != nil {
		t.Fatalf("count deleted event media: %v", err)
	}
	if allCount != 1 {
		t.Fatalf("expected total media count 1, got %d", allCount)
	}

	purgeDue, err := repos.mediaRepo.ListPurgeDue(context.Background(), 7, earlyDeletedAt.Add(31*24*time.Hour), 1)
	if err != nil {
		t.Fatalf("list purge due media: %v", err)
	}
	if len(purgeDue) != 1 || purgeDue[0].ID != first.ID {
		t.Fatalf("unexpected purge due page: %+v", purgeDue)
	}

	otherOwnerEvent := createMediaTestEvent(t, repos, 8, "Owner 8")
	otherOwnerMedia := createMediaRecord(t, repos.mediaRepo, 8, otherOwnerEvent.ID, "purge-3", nil, nil)
	if _, err := repos.mediaRepo.SoftDelete(context.Background(), 8, otherOwnerMedia.ID, earlyDeletedAt, earlyDeletedAt.Add(30*24*time.Hour)); err != nil {
		t.Fatalf("soft delete other owner media: %v", err)
	}

	crossOwnerPurgeDue, err := repos.mediaRepo.ListPurgeDue(context.Background(), 7, earlyDeletedAt.Add(31*24*time.Hour), 10)
	if err != nil {
		t.Fatalf("list owner-scoped purge due media: %v", err)
	}
	for _, item := range crossOwnerPurgeDue {
		if item.OwnerID != 7 {
			t.Fatalf("expected purge due query to stay owner-scoped, got %+v", item)
		}
	}

	purgeOwners, err := repos.mediaRepo.ListOwnersWithPurgeDue(context.Background(), earlyDeletedAt.Add(31*24*time.Hour), 10)
	if err != nil {
		t.Fatalf("list owners with purge due media: %v", err)
	}
	if len(purgeOwners) != 2 || purgeOwners[0] != 7 || purgeOwners[1] != 8 {
		t.Fatalf("unexpected purge owner list: %+v", purgeOwners)
	}

	restored, err := repos.mediaRepo.Restore(context.Background(), 7, first.ID)
	if err != nil {
		t.Fatalf("restore media: %v", err)
	}
	if restored.DeletedAt != nil || restored.PurgeAt != nil {
		t.Fatalf("expected restored media to clear recycle timestamps, got %+v", restored)
	}
}

func TestMediaRepoSoftDeleteBatchIsAtomicAndOwnerScoped(t *testing.T) {
	repos := newMediaTestRepos(t)
	event := createMediaTestEvent(t, repos, 7, "Owner 7")
	otherEvent := createMediaTestEvent(t, repos, 8, "Owner 8")
	first := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "batch-1", nil, nil)
	second := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "batch-2", nil, nil)
	third := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "batch-3", nil, nil)
	foreign := createMediaRecord(t, repos.mediaRepo, 8, otherEvent.ID, "batch-foreign", nil, nil)
	deletedAt := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)

	deleted, err := repos.mediaRepo.SoftDeleteBatch(context.Background(), 7, []int32{first.ID, second.ID}, deletedAt, deletedAt.Add(30*24*time.Hour))
	if err != nil {
		t.Fatalf("batch soft delete: %v", err)
	}
	if len(deleted) != 2 || deleted[0].ID != first.ID || deleted[1].ID != second.ID {
		t.Fatalf("unexpected deleted media: %+v", deleted)
	}

	if _, err := repos.mediaRepo.SoftDeleteBatch(context.Background(), 7, []int32{third.ID, foreign.ID}, deletedAt, deletedAt.Add(30*24*time.Hour)); err == nil {
		t.Fatal("expected cross-owner batch delete to fail")
	}
	if active, err := repos.mediaRepo.GetByID(context.Background(), 7, third.ID); err != nil {
		t.Fatalf("check third media: %v", err)
	} else if active == nil {
		t.Fatalf("expected third media to remain active after failed batch, got %+v", active)
	}
}

func TestMediaRepoPermanentlyDeleteRemovesOnlyDeletedRows(t *testing.T) {
	repos := newMediaTestRepos(t)
	event := createMediaTestEvent(t, repos, 7, "Owner 7")
	otherEvent := createMediaTestEvent(t, repos, 8, "Owner 8")

	active := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "active-sha", nil, nil)
	deletedAt := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	deleted := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "deleted-sha", &deletedAt, ptrTime(deletedAt.Add(30*24*time.Hour)))
	otherOwnerDeleted := createMediaRecord(t, repos.mediaRepo, 8, otherEvent.ID, "other-owner-sha", &deletedAt, ptrTime(deletedAt.Add(30*24*time.Hour)))

	if err := repos.mediaRepo.PermanentlyDelete(context.Background(), 7, deleted.ID); err == nil {
		t.Fatal("expected hard delete before purge claim to fail")
	}
	if _, err := repos.mediaRepo.ClaimForPurge(context.Background(), 7, deleted.ID); err != nil {
		t.Fatalf("claim deleted media for purge: %v", err)
	}
	if err := repos.mediaRepo.PermanentlyDelete(context.Background(), 7, deleted.ID); err != nil {
		t.Fatalf("permanently delete deleted media: %v", err)
	}

	if got, err := repos.mediaRepo.GetDeletedByID(context.Background(), 7, deleted.ID); err != nil {
		t.Fatalf("lookup deleted media after hard delete: %v", err)
	} else if got != nil {
		t.Fatalf("expected hard deleted media to disappear, got %+v", got)
	}

	if got, err := repos.mediaRepo.GetByID(context.Background(), 7, active.ID); err != nil {
		t.Fatalf("lookup active media after hard delete: %v", err)
	} else if got == nil || got.ID != active.ID {
		t.Fatalf("expected active media to remain, got %+v", got)
	}

	if got, err := repos.mediaRepo.GetDeletedByID(context.Background(), 8, otherOwnerDeleted.ID); err != nil {
		t.Fatalf("lookup other owner deleted media: %v", err)
	} else if got == nil || got.ID != otherOwnerDeleted.ID {
		t.Fatalf("expected other owner deleted media to remain, got %+v", got)
	}

	if err := repos.mediaRepo.PermanentlyDelete(context.Background(), 7, active.ID); err == nil {
		t.Fatal("expected hard delete of active media to fail")
	} else if httpErr := httpErrors.FromError(err); httpErr == nil || httpErr.Code != httpErrors.ErrNotFound.Code {
		t.Fatalf("expected not found for active hard delete, got %+v", err)
	}
}

func ptrTime(v time.Time) *time.Time {
	return &v
}

func TestMediaJobRepoResetFailedForRetryResetsOnlyFailedJobs(t *testing.T) {
	repos := newMediaTestRepos(t)
	event := createMediaTestEvent(t, repos, 7, "Owner 7")
	media := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "retry-sha", nil, nil)

	failedAt := time.Date(2026, 9, 4, 9, 0, 0, 0, time.UTC)
	failedJob := &biz.MediaProcessingJob{
		MediaID:     media.ID,
		JobType:     biz.MediaJobTypeImagePreview,
		Status:      biz.MediaJobStatusFailed,
		Attempts:    2,
		MaxAttempts: 3,
		NextRunAt:   failedAt.Add(-time.Hour),
		LockedAt:    ptrTime(failedAt.Add(-30 * time.Minute)),
		LockedBy:    "worker-a",
		LastError:   "boom",
	}
	created, err := repos.mediaJobRepo.CreateIfAbsent(context.Background(), 7, failedJob)
	if err != nil {
		t.Fatalf("create failed job: %v", err)
	}

	retriedAt := time.Date(2026, 9, 4, 10, 0, 0, 0, time.UTC)
	reset, err := repos.mediaJobRepo.ResetFailedForRetry(context.Background(), 7, media.ID, biz.MediaJobTypeImagePreview, retriedAt)
	if err != nil {
		t.Fatalf("reset failed job for retry: %v", err)
	}
	if reset == nil || reset.ID != created.ID || reset.Status != biz.MediaJobStatusPending || reset.Attempts != 0 || reset.LockedAt != nil || reset.LockedBy != "" || reset.LastError != "" || !reset.NextRunAt.Equal(retriedAt) {
		t.Fatalf("unexpected reset job state: %+v", reset)
	}

	missing, err := repos.mediaJobRepo.ResetFailedForRetry(context.Background(), 7, media.ID, biz.MediaJobTypeImageThumbnail, retriedAt)
	if err != nil {
		t.Fatalf("reset missing failed job: %v", err)
	}
	if missing != nil {
		t.Fatalf("expected nil for missing failed job reset, got %+v", missing)
	}

	if _, err := repos.mediaJobRepo.CreateIfAbsent(context.Background(), 8, failedJob); err == nil {
		t.Fatal("expected cross-owner create to fail before reset test")
	}
}

func TestMediaJobRepoCreateIfAbsentAndAcquireLeaseRecovery(t *testing.T) {
	repos := newMediaTestRepos(t)
	event := createMediaTestEvent(t, repos, 7, "Owner 7")
	media := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "job-sha", nil, nil)

	job := &biz.MediaProcessingJob{
		MediaID:     media.ID,
		JobType:     biz.MediaJobTypeImageThumbnail,
		Status:      biz.MediaJobStatusPending,
		Attempts:    0,
		MaxAttempts: 3,
		NextRunAt:   time.Date(2026, 9, 4, 10, 0, 0, 0, time.UTC),
	}
	created, err := repos.mediaJobRepo.CreateIfAbsent(context.Background(), 7, job)
	if err != nil {
		t.Fatalf("create media processing job: %v", err)
	}
	if created == nil || created.ID <= 0 {
		t.Fatalf("unexpected created media processing job: %+v", created)
	}

	idempotent, err := repos.mediaJobRepo.CreateIfAbsent(context.Background(), 7, job)
	if err != nil {
		t.Fatalf("idempotent media processing job create: %v", err)
	}
	if idempotent == nil || idempotent.ID != created.ID {
		t.Fatalf("expected existing job on duplicate create, got %+v", idempotent)
	}

	crossOwnerCreate, err := repos.mediaJobRepo.CreateIfAbsent(context.Background(), 8, job)
	if crossOwnerCreate != nil {
		t.Fatalf("expected cross-owner job create to fail, got %+v", crossOwnerCreate)
	}
	httpErr := httpErrors.FromError(err)
	if httpErr == nil || httpErr.Code != httpErrors.ErrNotFound.Code {
		t.Fatalf("expected ErrNotFound from cross-owner job create, got %+v", err)
	}

	acquiredAt := time.Date(2026, 9, 4, 10, 1, 0, 0, time.UTC)
	acquired, err := repos.mediaJobRepo.AcquireNextRunnable(context.Background(), 7, acquiredAt, 5*time.Minute, "worker-a")
	if err != nil {
		t.Fatalf("acquire job: %v", err)
	}
	if acquired == nil || acquired.ID != created.ID || acquired.Status != biz.MediaJobStatusRunning || acquired.LockedBy != "worker-a" {
		t.Fatalf("unexpected acquired media processing job: %+v", acquired)
	}

	notAvailable, err := repos.mediaJobRepo.AcquireNextRunnable(context.Background(), 8, acquiredAt.Add(time.Minute), 5*time.Minute, "worker-b")
	if err != nil {
		t.Fatalf("acquire unavailable job: %v", err)
	}
	if notAvailable != nil {
		t.Fatalf("expected other owner to see no runnable job, got %+v", notAvailable)
	}

	jobOwners, err := repos.mediaJobRepo.ListOwnersWithRunnableJobs(context.Background(), acquiredAt.Add(6*time.Minute), 5*time.Minute, 10)
	if err != nil {
		t.Fatalf("list owners with runnable jobs: %v", err)
	}
	if len(jobOwners) != 1 || jobOwners[0] != 7 {
		t.Fatalf("unexpected runnable job owner list: %+v", jobOwners)
	}

	reacquired, err := repos.mediaJobRepo.AcquireNextRunnable(context.Background(), 7, acquiredAt.Add(6*time.Minute), 5*time.Minute, "worker-b")
	if err != nil {
		t.Fatalf("reacquire expired lease job: %v", err)
	}
	if reacquired == nil || reacquired.ID != created.ID || reacquired.LockedBy != "worker-b" {
		t.Fatalf("unexpected reacquired media processing job: %+v", reacquired)
	}

	succeededAt := acquiredAt.Add(7 * time.Minute)
	succeeded, err := repos.mediaJobRepo.MarkSucceeded(context.Background(), 7, reacquired.ID, "worker-b", succeededAt)
	if err != nil {
		t.Fatalf("mark job succeeded: %v", err)
	}
	if succeeded == nil || succeeded.Status != biz.MediaJobStatusSuccess || succeeded.LockedAt != nil || succeeded.LockedBy != "" {
		t.Fatalf("unexpected succeeded media processing job: %+v", succeeded)
	}

	failed, err := repos.mediaJobRepo.MarkFailed(context.Background(), 7, reacquired.ID, "worker-b", "stale-worker", succeededAt.Add(time.Minute), nil)
	if failed != nil {
		t.Fatalf("expected nil failed update from stale worker, got %+v", failed)
	}
	httpErr = httpErrors.FromError(err)
	if httpErr == nil || httpErr.Code != httpErrors.ErrConflict.Code {
		t.Fatalf("expected ErrConflict from stale worker job failure update, got %+v", err)
	}
}

func TestMediaConvertersRejectUint64Overflow(t *testing.T) {
	maxPlusOne := uint64(math.MaxInt32) + 1
	one := uint64(1)

	if got, err := toBizMediaUploadSession(&MediaUploadSession{
		ID:      "upload-overflow",
		OwnerID: maxPlusOne,
		EventID: &one,
	}); err == nil || got != nil {
		t.Fatalf("expected upload session owner overflow error, got=%+v err=%v", got, err)
	}
	if got, err := toBizMediaUploadSession(&MediaUploadSession{
		ID:      "upload-overflow",
		OwnerID: 1,
		EventID: &maxPlusOne,
	}); err == nil || got != nil {
		t.Fatalf("expected upload session event overflow error, got=%+v err=%v", got, err)
	}

	if got, err := toBizMedia(&Media{
		ID:      maxPlusOne,
		OwnerID: 1,
		EventID: 1,
	}); err == nil || got != nil {
		t.Fatalf("expected media id overflow error, got=%+v err=%v", got, err)
	}
	if got, err := toBizMedia(&Media{
		ID:      1,
		OwnerID: maxPlusOne,
		EventID: 1,
	}); err == nil || got != nil {
		t.Fatalf("expected media owner overflow error, got=%+v err=%v", got, err)
	}
	if got, err := toBizMedia(&Media{
		ID:      1,
		OwnerID: 1,
		EventID: maxPlusOne,
	}); err == nil || got != nil {
		t.Fatalf("expected media event overflow error, got=%+v err=%v", got, err)
	}

	if got, err := toBizMediaJob(&MediaProcessingJob{
		ID:      maxPlusOne,
		MediaID: 1,
	}); err == nil || got != nil {
		t.Fatalf("expected media job id overflow error, got=%+v err=%v", got, err)
	}
	if got, err := toBizMediaJob(&MediaProcessingJob{
		ID:      1,
		MediaID: maxPlusOne,
	}); err == nil || got != nil {
		t.Fatalf("expected media job media_id overflow error, got=%+v err=%v", got, err)
	}
}

func newMediaTestRepos(t *testing.T) *mediaTestRepos {
	t.Helper()

	db := openAccountTestDB(t)
	if err := db.AutoMigrate(&MediaUploadSession{}, &Media{}, &MediaProcessingJob{}); err != nil {
		t.Fatalf("auto migrate media test tables: %v", err)
	}

	logger := log.NewStdLogger(io.Discard)
	data := &Data{
		log: log.NewHelper(logger),
		db:  db,
	}
	resetMediaTestTables(t, data)

	return &mediaTestRepos{
		data:         data,
		planRepo:     NewPlanRepo(data, logger).(*PlanRepo),
		eventRepo:    NewEventRepo(data, logger).(*EventRepo),
		sessionRepo:  NewMediaUploadSessionRepo(data, logger).(*MediaUploadSessionRepo),
		mediaRepo:    NewMediaRepo(data, logger).(*MediaRepo),
		mediaJobRepo: NewMediaJobRepo(data, logger).(*MediaJobRepo),
	}
}

func resetMediaTestTables(t *testing.T, data *Data) {
	t.Helper()

	statements := []string{
		"DELETE FROM media_processing_jobs",
		"DELETE FROM media_upload_sessions",
		"DELETE FROM media",
		"DELETE FROM events",
		"DELETE FROM plans",
		"DELETE FROM auth_sessions",
		"DELETE FROM accounts",
	}
	for _, statement := range statements {
		if err := data.db.WithContext(context.Background()).Exec(statement).Error; err != nil {
			t.Fatalf("exec %q: %v", statement, err)
		}
	}
}

func createMediaTestEvent(t *testing.T, repos *mediaTestRepos, ownerID int32, name string) *biz.Event {
	t.Helper()

	plan := createEventTestPlan(t, repos.planRepo, ownerID, name+"-plan")
	return createEventRecord(t, repos.eventRepo, ownerID, plan.ID, name, "")
}

func createMediaUploadSessionRecord(t *testing.T, repo *MediaUploadSessionRepo, ownerID int32, eventID int32, id string, status string, expiresAt time.Time) *biz.MediaUploadSession {
	t.Helper()

	session, err := repo.Create(context.Background(), &biz.MediaUploadSession{
		ID:           id,
		OwnerID:      ownerID,
		EventID:      eventID,
		ObjectKey:    "lifevault/dev/accounts/7/events/1/" + id + "/original/photo.jpg",
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		MediaType:    biz.MediaTypeImage,
		SizeBytes:    128,
		SHA256:       "sha-" + id,
		Status:       status,
		ExpiresAt:    expiresAt,
	})
	if err != nil {
		t.Fatalf("create media upload session: %v", err)
	}
	return session
}

func createMediaRecord(t *testing.T, repo *MediaRepo, ownerID int32, eventID int32, fingerprint string, deletedAt *time.Time, purgeAt *time.Time) *biz.Media {
	t.Helper()

	media, err := repo.Create(context.Background(), &biz.Media{
		OwnerID:          ownerID,
		EventID:          eventID,
		OriginalName:     "photo.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        biz.MediaTypeImage,
		SizeBytes:        128,
		SHA256:           "",
		Fingerprint:      fingerprint,
		OriginalKey:      "lifevault/dev/accounts/7/events/1/upload-" + fingerprint + "/original/photo.jpg",
		UploadStatus:     biz.MediaUploadStatusConfirmed,
		ProcessingStatus: biz.MediaProcessingStatusPending,
		DeletedAt:        deletedAt,
		PurgeAt:          purgeAt,
	})
	if err != nil {
		t.Fatalf("create media: %v", err)
	}
	return media
}
