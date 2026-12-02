package biz

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"

	"lifevault-service/internal/auth"
	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
)

type mediaTxMarker struct{}

func TestConfirmUploadPreservesCOSDependencyFailure(t *testing.T) {
	session := &MediaUploadSession{ID: "u", OwnerID: 7, EventID: 33, ObjectKey: "prefix/accounts/7/events/33/u/original/a.jpg", MediaType: MediaTypeImage, MimeType: "image/jpeg", SizeBytes: 10, Status: MediaUploadSessionStatusIssued, ExpiresAt: time.Now().Add(time.Hour)}
	uc := newMediaUsecaseForTest(t, mediaEventRepoFake{}, &mediaUploadSessionRepoFake{getByIDFn: func(context.Context, int32, string) (*MediaUploadSession, error) { return session, nil }}, &mediaRepoFake{}, &mediaJobRepoFake{}, &mediaStorageFake{headFn: func(context.Context, string) (*storage.ObjectInfo, error) {
		return nil, httpErrors.E(httpErrors.ErrDependencyUnavailable)
	}})
	_, err := uc.ConfirmUpload(auth.WithAccountID(context.Background(), 7), &ConfirmUploadInput{UploadID: "u"})
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrDependencyUnavailable.Code {
		t.Fatalf("got %v, want dependency failure", err)
	}
}

type mediaTxFake struct{}

func (mediaTxFake) ExecTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(context.WithValue(ctx, mediaTxMarker{}, true))
}

type mediaEventRepoFake struct {
	getFn        func(context.Context, int32, int32) (*Event, error)
	getDeletedFn func(context.Context, int32, int32) (*Event, error)
}

func (r mediaEventRepoFake) Create(context.Context, int32, *Event) (*Event, error) { return nil, nil }

func (r mediaEventRepoFake) GetByID(ctx context.Context, ownerID int32, id int32) (*Event, error) {
	if r.getFn != nil {
		return r.getFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r mediaEventRepoFake) GetDeletedByID(ctx context.Context, ownerID int32, id int32) (*Event, error) {
	if r.getDeletedFn != nil {
		return r.getDeletedFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r mediaEventRepoFake) ListByPlan(context.Context, int32, int32) ([]*Event, error) {
	return nil, nil
}
func (r mediaEventRepoFake) ListDeleted(context.Context, int32) ([]*Event, error)  { return nil, nil }
func (r mediaEventRepoFake) CountDeleted(context.Context, int32) (int64, error)    { return 0, nil }
func (r mediaEventRepoFake) Update(context.Context, int32, *Event) (*Event, error) { return nil, nil }
func (r mediaEventRepoFake) Move(context.Context, int32, int32, int32) (*Event, error) {
	return nil, nil
}
func (r mediaEventRepoFake) SoftDelete(context.Context, int32, int32, time.Time) error { return nil }
func (r mediaEventRepoFake) Restore(context.Context, int32, int32) (*Event, error)     { return nil, nil }
func (r mediaEventRepoFake) PermanentlyDelete(context.Context, int32, int32) error     { return nil }

type mediaUploadSessionRepoFake struct {
	createFn  func(context.Context, *MediaUploadSession) (*MediaUploadSession, error)
	getByIDFn func(context.Context, int32, string) (*MediaUploadSession, error)
	confirmFn func(context.Context, int32, string, time.Time) (*MediaUploadSession, error)
	created   []*MediaUploadSession
	confirmed []string
}

func (r *mediaUploadSessionRepoFake) Create(ctx context.Context, session *MediaUploadSession) (*MediaUploadSession, error) {
	if r.createFn != nil {
		return r.createFn(ctx, session)
	}
	r.created = append(r.created, session)
	return session, nil
}

func (r *mediaUploadSessionRepoFake) GetByID(ctx context.Context, ownerID int32, id string) (*MediaUploadSession, error) {
	if r.getByIDFn != nil {
		return r.getByIDFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r *mediaUploadSessionRepoFake) ConfirmIssued(ctx context.Context, ownerID int32, id string, confirmedAt time.Time) (*MediaUploadSession, error) {
	r.confirmed = append(r.confirmed, id)
	if r.confirmFn != nil {
		return r.confirmFn(ctx, ownerID, id, confirmedAt)
	}
	return nil, nil
}

type mediaRepoFake struct {
	findFn             func(context.Context, int32, int32, string) (*Media, error)
	listFn             func(context.Context, int32, int32, bool) ([]*Media, error)
	countByEventFn     func(context.Context, int32, int32, bool) (int64, error)
	countDeletedFn     func(context.Context, int32, int32) (int64, error)
	createFn           func(context.Context, *Media) (*Media, error)
	getByIDFn          func(context.Context, int32, int32) (*Media, error)
	getDeletedByIDFn   func(context.Context, int32, int32) (*Media, error)
	updateProcessingFn func(context.Context, int32, int32, *MediaProcessingPatch) (*Media, error)
	softDeleteFn       func(context.Context, int32, int32, time.Time, time.Time) (*Media, error)
	restoreFn          func(context.Context, int32, int32) (*Media, error)
	permanentDeleteFn  func(context.Context, int32, int32) error
	claimPurgeFn       func(context.Context, int32, int32) (*Media, error)
	created            []*Media
	updatedProcessing  []*MediaProcessingPatch
	softDeleted        []int32
	restored           []int32
	permanentlyDeleted []int32
}

func (r *mediaRepoFake) Create(ctx context.Context, media *Media) (*Media, error) {
	if r.createFn != nil {
		return r.createFn(ctx, media)
	}
	r.created = append(r.created, media)
	return media, nil
}

func (r *mediaRepoFake) GetByID(ctx context.Context, ownerID int32, id int32) (*Media, error) {
	if r.getByIDFn != nil {
		return r.getByIDFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r *mediaRepoFake) GetDeletedByID(ctx context.Context, ownerID int32, id int32) (*Media, error) {
	if r.getDeletedByIDFn != nil {
		return r.getDeletedByIDFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r *mediaRepoFake) ListByEvent(ctx context.Context, ownerID int32, eventID int32, includeDeleted bool) ([]*Media, error) {
	if r.listFn != nil {
		return r.listFn(ctx, ownerID, eventID, includeDeleted)
	}
	return nil, nil
}

func (r *mediaRepoFake) FindByEventFingerprint(ctx context.Context, ownerID int32, eventID int32, fingerprint string) (*Media, error) {
	if r.findFn != nil {
		return r.findFn(ctx, ownerID, eventID, fingerprint)
	}
	return nil, nil
}

func (r *mediaRepoFake) UpdateProcessing(ctx context.Context, ownerID int32, id int32, patch *MediaProcessingPatch) (*Media, error) {
	if r.updateProcessingFn != nil {
		return r.updateProcessingFn(ctx, ownerID, id, patch)
	}
	r.updatedProcessing = append(r.updatedProcessing, patch)
	return nil, nil
}

func (r *mediaRepoFake) SoftDelete(ctx context.Context, ownerID int32, id int32, deletedAt time.Time, purgeAt time.Time) (*Media, error) {
	if r.softDeleteFn != nil {
		return r.softDeleteFn(ctx, ownerID, id, deletedAt, purgeAt)
	}
	r.softDeleted = append(r.softDeleted, id)
	return nil, nil
}

func (r *mediaRepoFake) SoftDeleteBatch(ctx context.Context, ownerID int32, ids []int32, deletedAt time.Time, purgeAt time.Time) ([]*Media, error) {
	for _, id := range ids {
		media, err := r.GetByID(ctx, ownerID, id)
		if err != nil {
			return nil, err
		}
		if media == nil {
			return nil, httpErrors.E(httpErrors.ErrNotFound)
		}
	}
	items := make([]*Media, 0, len(ids))
	for _, id := range ids {
		deleted, err := r.SoftDelete(ctx, ownerID, id, deletedAt, purgeAt)
		if err != nil {
			return nil, err
		}
		items = append(items, deleted)
	}
	return items, nil
}

func (r *mediaRepoFake) Restore(ctx context.Context, ownerID int32, id int32) (*Media, error) {
	if r.restoreFn != nil {
		return r.restoreFn(ctx, ownerID, id)
	}
	r.restored = append(r.restored, id)
	return nil, nil
}

func (r *mediaRepoFake) PermanentlyDelete(ctx context.Context, ownerID int32, id int32) error {
	if r.permanentDeleteFn != nil {
		return r.permanentDeleteFn(ctx, ownerID, id)
	}
	r.permanentlyDeleted = append(r.permanentlyDeleted, id)
	return nil
}

func (r *mediaRepoFake) ListPurgeDue(context.Context, int32, time.Time, int) ([]*Media, error) {
	return nil, nil
}
func (r *mediaRepoFake) ListOwnersWithPurgeDue(context.Context, time.Time, int) ([]int32, error) {
	return nil, nil
}
func (r *mediaRepoFake) CountByEvent(ctx context.Context, ownerID int32, eventID int32, includeDeleted bool) (int64, error) {
	if r.countByEventFn != nil {
		return r.countByEventFn(ctx, ownerID, eventID, includeDeleted)
	}
	return 0, nil
}
func (r *mediaRepoFake) CountDeletedByEvent(ctx context.Context, ownerID int32, eventID int32) (int64, error) {
	if r.countDeletedFn != nil {
		return r.countDeletedFn(ctx, ownerID, eventID)
	}
	return 0, nil
}

type mediaJobRepoFake struct {
	createFn  func(context.Context, int32, *MediaProcessingJob) (*MediaProcessingJob, error)
	resetFn   func(context.Context, int32, int32, string, time.Time) (*MediaProcessingJob, error)
	listFn    func(context.Context, int32, int32) ([]*MediaProcessingJob, error)
	active    bool
	activeErr error
	created   []*MediaProcessingJob
	resumed   []int32
	resets    []struct {
		mediaID int32
		jobType string
	}
}

func (r *mediaJobRepoFake) CreateIfAbsent(ctx context.Context, ownerID int32, job *MediaProcessingJob) (*MediaProcessingJob, error) {
	if r.createFn != nil {
		return r.createFn(ctx, ownerID, job)
	}
	r.created = append(r.created, job)
	return job, nil
}

func (r *mediaJobRepoFake) ResetFailedForRetry(ctx context.Context, ownerID int32, mediaID int32, jobType string, nextRunAt time.Time) (*MediaProcessingJob, error) {
	if r.resetFn != nil {
		return r.resetFn(ctx, ownerID, mediaID, jobType, nextRunAt)
	}
	r.resets = append(r.resets, struct {
		mediaID int32
		jobType string
	}{mediaID: mediaID, jobType: jobType})
	return nil, nil
}

func (r *mediaJobRepoFake) ListByMediaID(ctx context.Context, ownerID int32, mediaID int32) ([]*MediaProcessingJob, error) {
	if r.listFn != nil {
		return r.listFn(ctx, ownerID, mediaID)
	}
	return nil, nil
}

func (r *mediaJobRepoFake) AcquireNextRunnable(context.Context, int32, time.Time, time.Duration, string) (*MediaProcessingJob, error) {
	return nil, nil
}

func (r *mediaJobRepoFake) ListOwnersWithRunnableJobs(context.Context, time.Time, time.Duration, int) ([]int32, error) {
	return nil, nil
}

func (r *mediaJobRepoFake) MarkSucceeded(context.Context, int32, int32, string, time.Time) (*MediaProcessingJob, error) {
	return nil, nil
}

func (r *mediaJobRepoFake) MarkFailed(context.Context, int32, int32, string, string, time.Time, *time.Time) (*MediaProcessingJob, error) {
	return nil, nil
}

func (r *mediaRepoFake) ClaimForPurge(ctx context.Context, ownerID int32, id int32) (*Media, error) {
	if r.claimPurgeFn != nil {
		return r.claimPurgeFn(ctx, ownerID, id)
	}
	return r.GetDeletedByID(ctx, ownerID, id)
}

func (r *mediaJobRepoFake) ResumePausedForRestore(_ context.Context, _ int32, mediaID int32, _ time.Time) error {
	r.resumed = append(r.resumed, mediaID)
	return nil
}

func (r *mediaJobRepoFake) HasActiveMediaLease(context.Context, int32, int32) (bool, error) {
	return r.active, r.activeErr
}

type mediaStorageFake struct {
	issueFn   func(context.Context, string, int64, string, time.Duration) (*storage.UploadGrant, error)
	headFn    func(context.Context, string) (*storage.ObjectInfo, error)
	presignFn func(context.Context, string, time.Duration) (*storage.PresignedURL, error)
	deleteFn  func(context.Context, string) error
	issued    []*storage.UploadGrant
	heads     []string
	presigns  []struct {
		key string
		ttl time.Duration
	}
	deletes []string
}

func (s *mediaStorageFake) IssueUploadGrant(ctx context.Context, objectKey string, sizeBytes int64, mimeType string, ttl time.Duration) (*storage.UploadGrant, error) {
	if s.issueFn != nil {
		return s.issueFn(ctx, objectKey, sizeBytes, mimeType, ttl)
	}
	grant := &storage.UploadGrant{
		TemporarySecretID:  "tmp-id",
		TemporarySecretKey: "tmp-key",
		SessionToken:       "tmp-token",
		ExpiredAt:          time.Now().UTC().Add(ttl),
		Region:             "ap-test",
		Bucket:             "bucket",
		ObjectKey:          objectKey,
	}
	s.issued = append(s.issued, grant)
	return grant, nil
}

func (s *mediaStorageFake) HeadObject(ctx context.Context, objectKey string) (*storage.ObjectInfo, error) {
	s.heads = append(s.heads, objectKey)
	if s.headFn != nil {
		return s.headFn(ctx, objectKey)
	}
	return nil, nil
}

func (s *mediaStorageFake) GetObject(context.Context, string) (io.ReadCloser, *storage.ObjectInfo, error) {
	return nil, nil, nil
}
func (s *mediaStorageFake) PutObject(context.Context, string, io.Reader, int64, string) (*storage.ObjectInfo, error) {
	return nil, nil
}
func (s *mediaStorageFake) PresignGet(ctx context.Context, key string, ttl time.Duration) (*storage.PresignedURL, error) {
	s.presigns = append(s.presigns, struct {
		key string
		ttl time.Duration
	}{key: key, ttl: ttl})
	if s.presignFn != nil {
		return s.presignFn(ctx, key, ttl)
	}
	return &storage.PresignedURL{URL: "https://example.test/" + key, ExpiredAt: time.Now().UTC().Add(ttl), ObjectKey: key}, nil
}
func (s *mediaStorageFake) DeleteObject(ctx context.Context, key string) error {
	s.deletes = append(s.deletes, key)
	if s.deleteFn != nil {
		return s.deleteFn(ctx, key)
	}
	return nil
}

func newMediaUsecaseForTest(t *testing.T, eventRepo EventRepo, sessionRepo MediaUploadSessionRepo, mediaRepo MediaRepo, jobRepo MediaJobRepo, storageBackend storage.ObjectStorage) *MediaUsecase {
	t.Helper()
	return NewMediaUsecase(
		eventRepo,
		sessionRepo,
		mediaRepo,
		jobRepo,
		mediaTxFake{},
		storageBackend,
		&conf.Storage{
			Cos: &conf.Storage_COS{
				ObjectPrefix: "lifevault/dev",
				UploadTtl:    durationpb.New(15 * time.Minute),
			},
		},
		log.NewStdLogger(io.Discard),
	)
}

func TestMediaUsecasePrepareUploadIssuesGrantAndPersistsSession(t *testing.T) {
	eventRepo := mediaEventRepoFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
			if ownerID != 7 || id != 33 {
				t.Fatalf("unexpected owner/event: %d %d", ownerID, id)
			}
			return &Event{ID: 33, OwnerID: 7, Name: "Trip"}, nil
		},
	}
	sessions := &mediaUploadSessionRepoFake{}
	var seenMime string
	storageBackend := &mediaStorageFake{}
	storageBackend.issueFn = func(_ context.Context, objectKey string, sizeBytes int64, mimeType string, ttl time.Duration) (*storage.UploadGrant, error) {
		seenMime = mimeType
		grant := &storage.UploadGrant{
			TemporarySecretID:  "tmp-id",
			TemporarySecretKey: "tmp-key",
			SessionToken:       "tmp-token",
			ExpiredAt:          time.Now().UTC().Add(ttl),
			Region:             "ap-test",
			Bucket:             "bucket",
			ObjectKey:          objectKey,
		}
		storageBackend.issued = append(storageBackend.issued, grant)
		return grant, nil
	}
	uc := newMediaUsecaseForTest(t, eventRepo, sessions, &mediaRepoFake{}, &mediaJobRepoFake{}, storageBackend)

	data, err := uc.PrepareUpload(auth.WithAccountID(context.Background(), 7), &PrepareUploadInput{
		EventID:      33,
		OriginalName: "photo.jpg",
		MimeType:     "  IMAGE/JPEG  ",
		SizeBytes:    1024,
		Fingerprint:  strings.Repeat("a", 64),
	})

	if err != nil {
		t.Fatalf("prepare upload: %v", err)
	}
	if data == nil || data.Credential == nil {
		t.Fatalf("unexpected prepare reply: %+v", data)
	}
	if data.UploadId == "" || data.ObjectKey == "" {
		t.Fatalf("expected upload id and object key, got %+v", data)
	}
	if data.Credential.TemporarySecretId != "tmp-id" || data.Credential.TemporarySecretKey != "tmp-key" {
		t.Fatalf("unexpected credential: %+v", data.Credential)
	}
	if seenMime != "image/jpeg" {
		t.Fatalf("expected normalized mime, got %q", seenMime)
	}
	if len(sessions.created) != 1 {
		t.Fatalf("expected one session create, got %d", len(sessions.created))
	}
	if sessions.created[0].ExpiresAt.Before(time.Now().Add(29 * 24 * time.Hour)) {
		t.Fatal("upload session must survive short-lived credentials for browser restart")
	}
	if got := sessions.created[0]; got == nil || got.ID != data.UploadId || got.ObjectKey != data.ObjectKey || got.Status != MediaUploadSessionStatusIssued || got.MimeType != "image/jpeg" {
		t.Fatalf("unexpected session create payload: %+v", got)
	}
	if len(storageBackend.issued) != 1 || storageBackend.issued[0].ObjectKey != data.ObjectKey {
		t.Fatalf("unexpected issue grant call: %+v", storageBackend.issued)
	}
}

func TestMediaUsecasePrepareUploadReturnsDuplicateForActiveOrDeletedMedia(t *testing.T) {
	duplicate := &Media{ID: 99, OwnerID: 7, EventID: 33, DeletedAt: nil, UploadStatus: MediaUploadStatusConfirmed}
	deleted := &Media{ID: 100, OwnerID: 7, EventID: 33, DeletedAt: timePtrMedia(time.Now().UTC())}
	sessionCreates := 0
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				return &Event{ID: id, OwnerID: ownerID, Name: "Trip"}, nil
			},
		},
		&mediaUploadSessionRepoFake{
			createFn: func(context.Context, *MediaUploadSession) (*MediaUploadSession, error) {
				sessionCreates++
				return nil, nil
			},
		},
		&mediaRepoFake{
			findFn: func(_ context.Context, ownerID int32, eventID int32, sha256 string) (*Media, error) {
				if ownerID != 7 || eventID != 33 || sha256 != strings.Repeat("b", 64) {
					t.Fatalf("unexpected duplicate lookup args: %d %d %s", ownerID, eventID, sha256)
				}
				return duplicate, nil
			},
			listFn: func(_ context.Context, ownerID int32, eventID int32, includeDeleted bool) ([]*Media, error) {
				if !includeDeleted {
					t.Fatal("expected deleted list lookup for duplicate detection")
				}
				return []*Media{deleted}, nil
			},
		},
		&mediaJobRepoFake{},
		&mediaStorageFake{},
	)

	data, err := uc.PrepareUpload(auth.WithAccountID(context.Background(), 7), &PrepareUploadInput{
		EventID:      33,
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		SizeBytes:    1024,
		Fingerprint:  strings.Repeat("b", 64),
	})

	if err != nil {
		t.Fatalf("prepare upload duplicate: %v", err)
	}
	if data == nil || data.Duplicate == nil {
		t.Fatalf("expected duplicate hint, got %+v", data)
	}
	if sessionCreates != 0 {
		t.Fatalf("expected no session create on duplicate, got %d", sessionCreates)
	}
}

func TestMediaUsecasePrepareUploadUsesFingerprintIndexWithoutScanning(t *testing.T) {
	fingerprint := strings.Repeat("c", 64)
	active := &Media{ID: 41, OwnerID: 7, EventID: 33, UploadStatus: MediaUploadStatusConfirmed, Fingerprint: strings.ToUpper(fingerprint)}
	deleted := &Media{ID: 42, OwnerID: 7, EventID: 33, DeletedAt: timePtrMedia(time.Now().UTC()), UploadStatus: MediaUploadStatusConfirmed, Fingerprint: strings.ToUpper(fingerprint)}

	for _, tc := range []struct {
		name   string
		wantID int32
		media  *Media
	}{
		{
			name:   "active",
			wantID: 41,
			media:  active,
		},
		{
			name:   "deleted",
			wantID: 42,
			media:  deleted,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessionCreates := 0
			var listCalls int
			uc := newMediaUsecaseForTest(t,
				mediaEventRepoFake{
					getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
						return &Event{ID: id, OwnerID: ownerID, Name: "Trip"}, nil
					},
				},
				&mediaUploadSessionRepoFake{
					createFn: func(context.Context, *MediaUploadSession) (*MediaUploadSession, error) {
						sessionCreates++
						return nil, nil
					},
				},
				&mediaRepoFake{
					findFn: func(_ context.Context, _, _ int32, got string) (*Media, error) {
						if got != fingerprint {
							t.Fatalf("fingerprint=%q", got)
						}
						return tc.media, nil
					},
					listFn: func(ctx context.Context, ownerID int32, eventID int32, includeDeleted bool) ([]*Media, error) {
						listCalls++
						return nil, nil
					},
				},
				&mediaJobRepoFake{},
				&mediaStorageFake{},
			)

			data, err := uc.PrepareUpload(auth.WithAccountID(context.Background(), 7), &PrepareUploadInput{
				EventID:      33,
				OriginalName: "photo.jpg",
				MimeType:     "image/jpeg",
				SizeBytes:    1024,
				Fingerprint:  fingerprint,
			})

			if err != nil {
				t.Fatalf("prepare upload fallback duplicate: %v", err)
			}
			if data == nil || data.Duplicate == nil || data.Duplicate.MediaId != tc.wantID {
				t.Fatalf("unexpected duplicate result: %+v", data)
			}
			if sessionCreates != 0 {
				t.Fatalf("expected no session create on duplicate, got %d", sessionCreates)
			}
			if listCalls != 0 {
				t.Fatalf("unexpected full list scans: %d", listCalls)
			}
		})
	}
}

func TestMediaUsecasePrepareUploadRejectsInvalidShaAndName(t *testing.T) {
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				return &Event{ID: id, OwnerID: ownerID, Name: "Trip"}, nil
			},
		},
		&mediaUploadSessionRepoFake{},
		&mediaRepoFake{},
		&mediaJobRepoFake{},
		&mediaStorageFake{},
	)

	cases := []PrepareUploadInput{
		{EventID: 33, OriginalName: "../escape.jpg", MimeType: "image/jpeg", SizeBytes: 1024, Fingerprint: strings.Repeat("c", 64)},
		{EventID: 33, OriginalName: "photo.jpg", MimeType: "image/jpeg", SizeBytes: 1024, Fingerprint: "not-a-fingerprint"},
	}
	for _, input := range cases {
		_, err := uc.PrepareUpload(auth.WithAccountID(context.Background(), 7), &input)
		if err == nil {
			t.Fatalf("expected validation failure for %+v", input)
		}
	}
}

func TestMediaUsecaseConfirmUploadCreatesMediaAndJobsAndIsIdempotent(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	session := &MediaUploadSession{
		ID:           "upload-1",
		OwnerID:      7,
		EventID:      33,
		ObjectKey:    "lifevault/dev/accounts/7/events/33/upload-1/original/photo.jpg",
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		MediaType:    MediaTypeImage,
		SizeBytes:    1024,
		SHA256:       strings.Repeat("d", 64),
		Status:       MediaUploadSessionStatusIssued,
		ExpiresAt:    now.Add(10 * time.Minute),
	}
	createdMedias := 0
	jobTypes := make([]string, 0, 2)
	mediaRepo := &mediaRepoFake{
		findFn: func(_ context.Context, ownerID int32, eventID int32, sha256 string) (*Media, error) {
			if createdMedias == 0 {
				return nil, nil
			}
			return &Media{
				ID:               11,
				OwnerID:          ownerID,
				EventID:          eventID,
				OriginalName:     session.OriginalName,
				Extension:        ".jpg",
				MimeType:         session.MimeType,
				MediaType:        session.MediaType,
				SizeBytes:        session.SizeBytes,
				SHA256:           sha256,
				OriginalKey:      session.ObjectKey,
				UploadStatus:     MediaUploadStatusConfirmed,
				ProcessingStatus: MediaProcessingStatusPending,
			}, nil
		},
		createFn: func(_ context.Context, media *Media) (*Media, error) {
			createdMedias++
			return &Media{
				ID:               11,
				OwnerID:          media.OwnerID,
				EventID:          media.EventID,
				OriginalName:     media.OriginalName,
				Extension:        media.Extension,
				MimeType:         media.MimeType,
				MediaType:        media.MediaType,
				SizeBytes:        media.SizeBytes,
				SHA256:           media.SHA256,
				OriginalKey:      media.OriginalKey,
				UploadStatus:     media.UploadStatus,
				ProcessingStatus: media.ProcessingStatus,
			}, nil
		},
	}
	jobRepo := &mediaJobRepoFake{
		createFn: func(_ context.Context, ownerID int32, job *MediaProcessingJob) (*MediaProcessingJob, error) {
			jobTypes = append(jobTypes, job.JobType)
			if job.MaxAttempts != 3 || !job.NextRunAt.IsZero() {
				t.Fatalf("unexpected job payload: %+v", job)
			}
			return job, nil
		},
	}
	sessionRepo := &mediaUploadSessionRepoFake{
		getByIDFn: func(_ context.Context, ownerID int32, id string) (*MediaUploadSession, error) {
			if ownerID != 7 || id != session.ID {
				t.Fatalf("unexpected session lookup: %d %s", ownerID, id)
			}
			if createdMedias == 0 {
				return session, nil
			}
			confirmed := *session
			confirmed.Status = MediaUploadSessionStatusConfirmed
			confirmed.ConfirmedAt = &now
			return &confirmed, nil
		},
		confirmFn: func(_ context.Context, ownerID int32, id string, confirmedAt time.Time) (*MediaUploadSession, error) {
			if ownerID != 7 || id != session.ID {
				t.Fatalf("unexpected confirm lookup: %d %s", ownerID, id)
			}
			if confirmedAt.IsZero() {
				t.Fatal("expected confirm timestamp")
			}
			confirmed := *session
			confirmed.Status = MediaUploadSessionStatusConfirmed
			confirmed.ConfirmedAt = &confirmedAt
			return &confirmed, nil
		},
	}
	storageBackend := &mediaStorageFake{
		headFn: func(_ context.Context, objectKey string) (*storage.ObjectInfo, error) {
			if objectKey != session.ObjectKey {
				t.Fatalf("unexpected head key: %s", objectKey)
			}
			return &storage.ObjectInfo{
				ObjectKey:   objectKey,
				SizeBytes:   session.SizeBytes,
				ContentType: session.MimeType,
			}, nil
		},
	}
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				return &Event{ID: id, OwnerID: ownerID, Name: "Trip"}, nil
			},
		},
		sessionRepo,
		mediaRepo,
		jobRepo,
		storageBackend,
	)

	first, err := uc.ConfirmUpload(auth.WithAccountID(context.Background(), 7), &ConfirmUploadInput{UploadID: session.ID})
	if err != nil {
		t.Fatalf("first confirm upload: %v", err)
	}
	if first == nil || first.Media == nil || first.Media.Id != 11 {
		t.Fatalf("unexpected first confirm result: %+v", first)
	}

	second, err := uc.ConfirmUpload(auth.WithAccountID(context.Background(), 7), &ConfirmUploadInput{UploadID: session.ID})
	if err != nil {
		t.Fatalf("second confirm upload: %v", err)
	}
	if second == nil || second.Media == nil || second.Media.Id != 11 {
		t.Fatalf("unexpected second confirm result: %+v", second)
	}
	if createdMedias != 1 {
		t.Fatalf("expected one media create, got %d", createdMedias)
	}
	if len(jobTypes) != 1 || jobTypes[0] != MediaJobTypeProcessV2 {
		t.Fatalf("unexpected jobs: %+v", jobTypes)
	}
}

func TestMediaUsecaseConfirmUploadRejectsSessionForDeletedEvent(t *testing.T) {
	deletedAt := time.Now().UTC().Add(-time.Minute)
	session := &MediaUploadSession{
		ID:           "upload-deleted-event",
		OwnerID:      7,
		EventID:      33,
		ObjectKey:    "lifevault/dev/accounts/7/events/33/upload/original/photo.jpg",
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		MediaType:    MediaTypeImage,
		SizeBytes:    1024,
		Fingerprint:  strings.Repeat("a", 64),
		Status:       MediaUploadSessionStatusIssued,
		ExpiresAt:    time.Now().UTC().Add(time.Hour),
	}
	created := 0
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(context.Context, int32, int32) (*Event, error) { return nil, nil },
			getDeletedFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				if ownerID != 7 || id != session.EventID {
					t.Fatalf("unexpected event lookup: %d %d", ownerID, id)
				}
				return &Event{ID: id, OwnerID: ownerID, DeletedAt: &deletedAt}, nil
			},
		},
		&mediaUploadSessionRepoFake{getByIDFn: func(context.Context, int32, string) (*MediaUploadSession, error) {
			return session, nil
		}},
		&mediaRepoFake{createFn: func(context.Context, *Media) (*Media, error) {
			created++
			return &Media{ID: 11}, nil
		}},
		&mediaJobRepoFake{},
		&mediaStorageFake{headFn: func(_ context.Context, key string) (*storage.ObjectInfo, error) {
			return &storage.ObjectInfo{ObjectKey: key, SizeBytes: session.SizeBytes, ContentType: session.MimeType}, nil
		}},
	)

	_, err := uc.ConfirmUpload(auth.WithAccountID(context.Background(), 7), &ConfirmUploadInput{UploadID: session.ID})
	if httpErr := httpErrors.FromError(err); httpErr == nil || httpErr.Code != httpErrors.ErrConflict.Code {
		t.Fatalf("expected deleted-event conflict, got %v", err)
	}
	if created != 0 {
		t.Fatalf("created %d media rows for a deleted event", created)
	}
}

func TestMediaUsecaseConfirmUploadRecoversFromDuplicateCreate(t *testing.T) {
	session := &MediaUploadSession{
		ID:           "upload-dup",
		OwnerID:      7,
		EventID:      33,
		ObjectKey:    "lifevault/dev/accounts/7/events/33/upload-dup/original/photo.jpg",
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		MediaType:    MediaTypeImage,
		SizeBytes:    1024,
		Fingerprint:  strings.Repeat("9", 64),
		Status:       MediaUploadSessionStatusIssued,
		ExpiresAt:    time.Now().UTC().Add(10 * time.Minute),
	}
	existing := &Media{
		ID:               77,
		OwnerID:          7,
		EventID:          33,
		OriginalName:     "photo.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        MediaTypeImage,
		SizeBytes:        1024,
		SHA256:           "",
		Fingerprint:      session.Fingerprint,
		OriginalKey:      session.ObjectKey,
		UploadStatus:     MediaUploadStatusConfirmed,
		ProcessingStatus: MediaProcessingStatusPending,
	}
	jobCreates := 0
	mediaRepo := &mediaRepoFake{
		findFn: func(ctx context.Context, ownerID int32, eventID int32, fingerprint string) (*Media, error) {
			if ownerID != 7 || eventID != 33 || fingerprint != session.Fingerprint {
				t.Fatalf("unexpected duplicate lookup args: %d %d %s", ownerID, eventID, fingerprint)
			}
			if ctx.Value(mediaTxMarker{}) != nil {
				return nil, nil
			}
			return existing, nil
		},
		createFn: func(context.Context, *Media) (*Media, error) {
			return nil, httpErrors.E(httpErrors.ErrDuplicate)
		},
	}
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				return &Event{ID: id, OwnerID: ownerID, Name: "Trip"}, nil
			},
		},
		&mediaUploadSessionRepoFake{
			getByIDFn: func(context.Context, int32, string) (*MediaUploadSession, error) {
				return session, nil
			},
		},
		mediaRepo,
		&mediaJobRepoFake{
			createFn: func(context.Context, int32, *MediaProcessingJob) (*MediaProcessingJob, error) {
				jobCreates++
				return nil, nil
			},
		},
		&mediaStorageFake{
			headFn: func(context.Context, string) (*storage.ObjectInfo, error) {
				return &storage.ObjectInfo{ObjectKey: session.ObjectKey, SizeBytes: session.SizeBytes, ContentType: session.MimeType}, nil
			},
		},
	)

	data, err := uc.ConfirmUpload(auth.WithAccountID(context.Background(), 7), &ConfirmUploadInput{UploadID: session.ID})
	if err != nil {
		t.Fatalf("confirm upload duplicate recovery: %v", err)
	}
	if data == nil || data.Media == nil || data.Media.Id != existing.ID {
		t.Fatalf("expected existing media to be returned, got %+v", data)
	}
	if jobCreates != 0 {
		t.Fatalf("expected no job create on duplicate recovery, got %d", jobCreates)
	}
}

func TestMediaUsecaseConfirmUploadRejectsHeadMismatch(t *testing.T) {
	session := &MediaUploadSession{
		ID:           "upload-1",
		OwnerID:      7,
		EventID:      33,
		ObjectKey:    "lifevault/dev/accounts/7/events/33/upload-1/original/photo.jpg",
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		MediaType:    MediaTypeImage,
		SizeBytes:    1024,
		SHA256:       strings.Repeat("e", 64),
		Status:       MediaUploadSessionStatusIssued,
		ExpiresAt:    time.Now().UTC().Add(10 * time.Minute),
	}
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				return &Event{ID: id, OwnerID: ownerID, Name: "Trip"}, nil
			},
		},
		&mediaUploadSessionRepoFake{
			getByIDFn: func(context.Context, int32, string) (*MediaUploadSession, error) {
				return session, nil
			},
		},
		&mediaRepoFake{},
		&mediaJobRepoFake{},
		&mediaStorageFake{
			headFn: func(context.Context, string) (*storage.ObjectInfo, error) {
				return nil, errors.New("not found")
			},
		},
	)

	_, err := uc.ConfirmUpload(auth.WithAccountID(context.Background(), 7), &ConfirmUploadInput{UploadID: session.ID})
	if err == nil {
		t.Fatal("expected head missing error")
	}
}

func TestMediaUsecaseConfirmUploadRejectsSizeMismatch(t *testing.T) {
	session := &MediaUploadSession{
		ID:           "upload-1",
		OwnerID:      7,
		EventID:      33,
		ObjectKey:    "lifevault/dev/accounts/7/events/33/upload-1/original/photo.jpg",
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		MediaType:    MediaTypeImage,
		SizeBytes:    1024,
		SHA256:       strings.Repeat("f", 64),
		Status:       MediaUploadSessionStatusIssued,
		ExpiresAt:    time.Now().UTC().Add(10 * time.Minute),
	}
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				return &Event{ID: id, OwnerID: ownerID, Name: "Trip"}, nil
			},
		},
		&mediaUploadSessionRepoFake{
			getByIDFn: func(context.Context, int32, string) (*MediaUploadSession, error) {
				return session, nil
			},
		},
		&mediaRepoFake{},
		&mediaJobRepoFake{},
		&mediaStorageFake{
			headFn: func(context.Context, string) (*storage.ObjectInfo, error) {
				return &storage.ObjectInfo{ObjectKey: session.ObjectKey, SizeBytes: session.SizeBytes + 1, ContentType: session.MimeType}, nil
			},
		},
	)

	_, err := uc.ConfirmUpload(auth.WithAccountID(context.Background(), 7), &ConfirmUploadInput{UploadID: session.ID})
	if err == nil {
		t.Fatal("expected size mismatch error")
	}
}

func timePtrMedia(v time.Time) *time.Time {
	return &v
}

func TestMediaUsecasePrepareUploadRejectsDeletedEvent(t *testing.T) {
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(context.Context, int32, int32) (*Event, error) {
				return nil, nil
			},
		},
		&mediaUploadSessionRepoFake{},
		&mediaRepoFake{},
		&mediaJobRepoFake{},
		&mediaStorageFake{},
	)

	_, err := uc.PrepareUpload(auth.WithAccountID(context.Background(), 7), &PrepareUploadInput{
		EventID:      33,
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		SizeBytes:    1024,
		Fingerprint:  strings.Repeat("a", 64),
	})
	if err == nil {
		t.Fatal("expected missing event error")
	}
	if httpErrors.FromError(err) == nil {
		t.Fatalf("expected wrapped HTTP error, got %v", err)
	}
}

func TestMediaUsecaseLifecycleVisibilityDeleteAndRestore(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	active := &Media{
		ID:               11,
		OwnerID:          7,
		EventID:          33,
		OriginalName:     "photo.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        MediaTypeImage,
		SizeBytes:        1024,
		SHA256:           strings.Repeat("1", 64),
		OriginalKey:      "orig-key",
		PreviewKey:       "preview-key",
		ThumbnailKey:     "thumb-key",
		UploadStatus:     MediaUploadStatusConfirmed,
		ProcessingStatus: MediaProcessingStatusReady,
		CreatedAt:        now.Add(-time.Hour),
		UpdatedAt:        now.Add(-time.Minute),
	}
	deleted := &Media{
		ID:               12,
		OwnerID:          7,
		EventID:          33,
		OriginalName:     "deleted.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        MediaTypeImage,
		SizeBytes:        2048,
		SHA256:           strings.Repeat("2", 64),
		OriginalKey:      "deleted-orig-key",
		PreviewKey:       "deleted-preview-key",
		ThumbnailKey:     "deleted-thumb-key",
		UploadStatus:     MediaUploadStatusConfirmed,
		ProcessingStatus: MediaProcessingStatusFailed,
		ProcessingError:  "oops",
		DeletedAt:        timePtrMedia(now.Add(-48 * time.Hour)),
		PurgeAt:          timePtrMedia(now.Add(2 * 24 * time.Hour)),
		CreatedAt:        now.Add(-2 * time.Hour),
		UpdatedAt:        now.Add(-time.Hour),
	}
	otherOwner := &Media{
		ID:               21,
		OwnerID:          8,
		EventID:          33,
		OriginalName:     "other.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        MediaTypeImage,
		SizeBytes:        512,
		SHA256:           strings.Repeat("3", 64),
		OriginalKey:      "other-orig-key",
		UploadStatus:     MediaUploadStatusConfirmed,
		ProcessingStatus: MediaProcessingStatusPending,
	}

	mediaRepo := &mediaRepoFake{}
	mediaRepo.listFn = func(_ context.Context, ownerID int32, eventID int32, includeDeleted bool) ([]*Media, error) {
		if ownerID != 7 || eventID != 33 {
			return []*Media{otherOwner}, nil
		}
		items := []*Media{active, deleted}
		filtered := make([]*Media, 0, len(items))
		for _, item := range items {
			if includeDeleted {
				if item.DeletedAt != nil {
					filtered = append(filtered, item)
				}
				continue
			}
			if item.DeletedAt == nil {
				filtered = append(filtered, item)
			}
		}
		return filtered, nil
	}
	mediaRepo.countByEventFn = func(ctx context.Context, ownerID int32, eventID int32, includeDeleted bool) (int64, error) {
		items, err := mediaRepo.listFn(ctx, ownerID, eventID, false)
		return int64(len(items)), err
	}
	mediaRepo.countDeletedFn = func(ctx context.Context, ownerID int32, eventID int32) (int64, error) {
		items, err := mediaRepo.listFn(ctx, ownerID, eventID, true)
		return int64(len(items)), err
	}
	mediaRepo.getByIDFn = func(_ context.Context, ownerID int32, id int32) (*Media, error) {
		switch {
		case ownerID == 7 && id == active.ID:
			return active, nil
		case ownerID == 7 && id == deleted.ID:
			if deleted.DeletedAt == nil {
				return deleted, nil
			}
			return nil, nil
		default:
			return nil, nil
		}
	}
	mediaRepo.getDeletedByIDFn = func(_ context.Context, ownerID int32, id int32) (*Media, error) {
		if ownerID == 7 && id == deleted.ID && deleted.DeletedAt != nil {
			return deleted, nil
		}
		return nil, nil
	}
	mediaRepo.softDeleteFn = func(_ context.Context, ownerID int32, id int32, deletedAt time.Time, purgeAt time.Time) (*Media, error) {
		if ownerID != 7 || id != active.ID {
			t.Fatalf("unexpected soft delete target: %d %d", ownerID, id)
		}
		active.DeletedAt = &deletedAt
		active.PurgeAt = &purgeAt
		return active, nil
	}
	mediaRepo.restoreFn = func(_ context.Context, ownerID int32, id int32) (*Media, error) {
		if ownerID != 7 || id != deleted.ID {
			t.Fatalf("unexpected restore target: %d %d", ownerID, id)
		}
		deleted.DeletedAt = nil
		deleted.PurgeAt = nil
		return deleted, nil
	}

	storageBackend := &mediaStorageFake{}
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				if ownerID != 7 || id != 33 {
					t.Fatalf("unexpected event lookup: %d %d", ownerID, id)
				}
				return &Event{ID: 33, OwnerID: 7, Name: "Trip"}, nil
			},
		},
		&mediaUploadSessionRepoFake{},
		mediaRepo,
		&mediaJobRepoFake{},
		storageBackend,
	)

	list, err := uc.ListMedia(auth.WithAccountID(context.Background(), 7), 33)
	if err != nil {
		t.Fatalf("list media: %v", err)
	}
	if list == nil || list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != active.ID {
		t.Fatalf("unexpected active media list: %+v", list)
	}

	got, err := uc.GetMedia(auth.WithAccountID(context.Background(), 7), active.ID)
	if err != nil {
		t.Fatalf("get media: %v", err)
	}
	if got == nil || got.Media == nil || got.Media.Id != active.ID {
		t.Fatalf("unexpected media get result: %+v", got)
	}

	if _, err := uc.GetMedia(auth.WithAccountID(context.Background(), 7), deleted.ID); httpErrors.FromError(err) == nil || httpErrors.FromError(err).Code != httpErrors.ErrNotFound.Code {
		t.Fatalf("expected deleted media lookup to be not found, got %v", err)
	}

	deletedReply, err := uc.DeleteMedia(auth.WithAccountID(context.Background(), 7), active.ID)
	if err != nil {
		t.Fatalf("delete media: %v", err)
	}
	if deletedReply == nil || deletedReply.Media == nil || deletedReply.Media.Id != active.ID || deletedReply.Media.GetDeletedAt() == "" || deletedReply.Media.GetPurgeAt() == "" {
		t.Fatalf("unexpected delete reply: %+v", deletedReply)
	}
	if len(storageBackend.deletes) != 0 {
		t.Fatalf("expected soft delete not to touch object storage, got %+v", storageBackend.deletes)
	}
	if active.DeletedAt == nil || active.PurgeAt == nil || !active.PurgeAt.Equal(active.DeletedAt.Add(30*24*time.Hour)) {
		t.Fatalf("expected soft delete timestamps, got %+v", active)
	}

	deletedList, err := uc.ListDeletedMedia(auth.WithAccountID(context.Background(), 7), 33)
	if err != nil {
		t.Fatalf("list deleted media: %v", err)
	}
	if deletedList == nil || deletedList.Total != 2 || len(deletedList.Items) != 2 {
		t.Fatalf("unexpected deleted media list: %+v", deletedList)
	}

	restored, err := uc.RestoreMedia(auth.WithAccountID(context.Background(), 7), deleted.ID)
	if err != nil {
		t.Fatalf("restore media: %v", err)
	}
	if restored == nil || restored.Media == nil || restored.Media.Id != deleted.ID {
		t.Fatalf("unexpected restore reply: %+v", restored)
	}
	if deleted.DeletedAt != nil || deleted.PurgeAt != nil {
		t.Fatalf("expected restore to clear recycle fields, got %+v", deleted)
	}
}

func TestMediaUsecaseRestoreMediaRejectsDeletedEvent(t *testing.T) {
	deletedAt := time.Now().UTC().Add(-time.Hour)
	deletedMedia := &Media{ID: 41, OwnerID: 7, EventID: 33, DeletedAt: &deletedAt}
	mediaRepo := &mediaRepoFake{
		getDeletedByIDFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
			if ownerID != 7 || id != deletedMedia.ID {
				t.Fatalf("unexpected deleted media lookup: %d %d", ownerID, id)
			}
			return deletedMedia, nil
		},
		restoreFn: func(context.Context, int32, int32) (*Media, error) {
			t.Fatal("restore must not be called while the owning event is deleted")
			return nil, nil
		},
	}
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{
			getDeletedFn: func(_ context.Context, ownerID int32, id int32) (*Event, error) {
				if ownerID != 7 || id != deletedMedia.EventID {
					t.Fatalf("unexpected deleted event lookup: %d %d", ownerID, id)
				}
				return &Event{ID: deletedMedia.EventID, OwnerID: ownerID, DeletedAt: &deletedAt}, nil
			},
		},
		&mediaUploadSessionRepoFake{},
		mediaRepo,
		&mediaJobRepoFake{},
		&mediaStorageFake{},
	)

	_, err := uc.RestoreMedia(auth.WithAccountID(context.Background(), 7), deletedMedia.ID)
	httpErr := httpErrors.FromError(err)
	if httpErr == nil || httpErr.Code != httpErrors.ErrConflict.Code || httpErr.Message != "请先恢复所属事件，再恢复媒体" {
		t.Fatalf("expected deleted event restore guard, got %v", err)
	}
}

func TestMediaUsecaseRestoreMediaResumesOnlyPausedProcessingJobs(t *testing.T) {
	deletedAt := time.Now().UTC().Add(-time.Hour)
	deleted := &Media{ID: 41, OwnerID: 7, EventID: 33, DeletedAt: &deletedAt}
	jobs := &mediaJobRepoFake{}
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{getFn: func(context.Context, int32, int32) (*Event, error) {
			return &Event{ID: 33, OwnerID: 7}, nil
		}},
		&mediaUploadSessionRepoFake{},
		&mediaRepoFake{
			getDeletedByIDFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
				if ownerID != 7 || id != deleted.ID {
					t.Fatalf("unexpected deleted media lookup: %d %d", ownerID, id)
				}
				return deleted, nil
			},
			restoreFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
				if ownerID != 7 || id != deleted.ID {
					t.Fatalf("unexpected media restore: %d %d", ownerID, id)
				}
				return &Media{ID: id, OwnerID: ownerID, EventID: deleted.EventID}, nil
			},
		},
		jobs,
		&mediaStorageFake{},
	)

	if _, err := uc.RestoreMedia(auth.WithAccountID(context.Background(), 7), deleted.ID); err != nil {
		t.Fatalf("restore media: %v", err)
	}
	if len(jobs.resumed) != 1 || jobs.resumed[0] != deleted.ID {
		t.Fatalf("resumed job media IDs = %v, want [%d]", jobs.resumed, deleted.ID)
	}
}

func TestMediaUsecaseBatchDeleteMediaSoftDeletesAllRequestedItems(t *testing.T) {
	active := map[int32]*Media{
		11: {ID: 11, OwnerID: 7, EventID: 33, OriginalName: "one.jpg"},
		12: {ID: 12, OwnerID: 7, EventID: 33, OriginalName: "two.mp4"},
	}
	mediaRepo := &mediaRepoFake{}
	deletedIDs := make([]int32, 0, len(active))
	mediaRepo.getByIDFn = func(_ context.Context, ownerID int32, id int32) (*Media, error) {
		if ownerID != 7 {
			t.Fatalf("unexpected owner: %d", ownerID)
		}
		return active[id], nil
	}
	mediaRepo.softDeleteFn = func(_ context.Context, ownerID int32, id int32, deletedAt time.Time, purgeAt time.Time) (*Media, error) {
		if ownerID != 7 {
			t.Fatalf("unexpected soft delete owner: %d", ownerID)
		}
		item := active[id]
		deletedIDs = append(deletedIDs, id)
		item.DeletedAt = &deletedAt
		item.PurgeAt = &purgeAt
		return item, nil
	}

	uc := newMediaUsecaseForTest(t, mediaEventRepoFake{}, &mediaUploadSessionRepoFake{}, mediaRepo, &mediaJobRepoFake{}, &mediaStorageFake{})
	data, err := uc.BatchDeleteMedia(auth.WithAccountID(context.Background(), 7), []int32{11, 12})

	if err != nil {
		t.Fatalf("batch delete media: %v", err)
	}
	if data == nil || data.Total != 2 || len(data.Items) != 2 || data.Items[0].Id != 11 || data.Items[1].Id != 12 {
		t.Fatalf("unexpected batch delete reply: %+v", data)
	}
	if len(deletedIDs) != 2 || deletedIDs[0] != 11 || deletedIDs[1] != 12 {
		t.Fatalf("unexpected soft deleted ids: %+v", deletedIDs)
	}
	for _, item := range active {
		if item.DeletedAt == nil || item.PurgeAt == nil || !item.PurgeAt.Equal(item.DeletedAt.Add(30*24*time.Hour)) {
			t.Fatalf("expected recycle timestamps, got %+v", item)
		}
	}
}

func TestMediaUsecaseBatchDeleteMediaRejectsMissingItemWithoutDeletingAny(t *testing.T) {
	mediaRepo := &mediaRepoFake{}
	mediaRepo.getByIDFn = func(_ context.Context, _ int32, id int32) (*Media, error) {
		if id == 11 {
			return &Media{ID: id, OwnerID: 7, EventID: 33}, nil
		}
		return nil, nil
	}

	uc := newMediaUsecaseForTest(t, mediaEventRepoFake{}, &mediaUploadSessionRepoFake{}, mediaRepo, &mediaJobRepoFake{}, &mediaStorageFake{})
	_, err := uc.BatchDeleteMedia(auth.WithAccountID(context.Background(), 7), []int32{11, 12})

	if httpErr := httpErrors.FromError(err); httpErr == nil || httpErr.Code != httpErrors.ErrNotFound.Code {
		t.Fatalf("expected not found, got %v", err)
	}
	if len(mediaRepo.softDeleted) != 0 {
		t.Fatalf("expected no media to be deleted, got %+v", mediaRepo.softDeleted)
	}
}

func TestMediaUsecaseCreateURLSelectsKeyAndHonorsTTL(t *testing.T) {
	image := &Media{
		ID:               11,
		OwnerID:          7,
		EventID:          33,
		OriginalName:     "photo.jpg",
		Extension:        ".jpg",
		MimeType:         "image/jpeg",
		MediaType:        MediaTypeImage,
		OriginalKey:      "image-original-key",
		PreviewKey:       "image-preview-key",
		ThumbnailKey:     "image-thumbnail-key",
		UploadStatus:     MediaUploadStatusConfirmed,
		ProcessingStatus: MediaProcessingStatusReady,
	}
	video := &Media{
		ID:               12,
		OwnerID:          7,
		EventID:          33,
		OriginalName:     "clip.mp4",
		Extension:        ".mp4",
		MimeType:         "video/mp4",
		MediaType:        MediaTypeVideo,
		OriginalKey:      "video-original-key",
		PreviewKey:       "video-preview-key",
		CoverKey:         "video-cover-key",
		UploadStatus:     MediaUploadStatusConfirmed,
		ProcessingStatus: MediaProcessingStatusReady,
	}

	mediaRepo := &mediaRepoFake{
		getByIDFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
			if ownerID != 7 {
				return nil, nil
			}
			switch id {
			case image.ID:
				return image, nil
			case video.ID:
				return video, nil
			default:
				return nil, nil
			}
		},
	}
	var callOrder []string
	storageBackend := &mediaStorageFake{
		headFn: func(_ context.Context, key string) (*storage.ObjectInfo, error) {
			callOrder = append(callOrder, "head:"+key)
			return &storage.ObjectInfo{ObjectKey: key, SizeBytes: 1, ContentType: "image/jpeg"}, nil
		},
		presignFn: func(_ context.Context, key string, ttl time.Duration) (*storage.PresignedURL, error) {
			callOrder = append(callOrder, "presign:"+key)
			return &storage.PresignedURL{URL: "https://signed.example/" + key, ExpiredAt: time.Date(2026, 9, 4, 12, 5, 0, 0, time.UTC), ObjectKey: key}, nil
		},
	}
	uc := NewMediaUsecase(
		mediaEventRepoFake{},
		&mediaUploadSessionRepoFake{},
		mediaRepo,
		&mediaJobRepoFake{},
		mediaTxFake{},
		storageBackend,
		&conf.Storage{
			Cos: &conf.Storage_COS{
				ObjectPrefix: "lifevault/dev",
				UrlTtl:       durationpb.New(90 * time.Second),
			},
		},
		log.NewStdLogger(io.Discard),
	)

	data, err := uc.CreateURL(auth.WithAccountID(context.Background(), 7), image.ID, "original")
	if err != nil {
		t.Fatalf("create preview url: %v", err)
	}
	if data == nil || data.Usage != "original" || data.Url == "" || data.ExpiredAt == "" {
		t.Fatalf("unexpected create url reply: %+v", data)
	}
	if len(storageBackend.presigns) != 1 || storageBackend.presigns[0].key != image.OriginalKey || storageBackend.presigns[0].ttl != 90*time.Second {
		t.Fatalf("unexpected presign calls: %+v", storageBackend.presigns)
	}
	if len(storageBackend.heads) != 1 || storageBackend.heads[0] != image.OriginalKey {
		t.Fatalf("unexpected head calls: %+v", storageBackend.heads)
	}
	if len(callOrder) != 2 || callOrder[0] != "head:"+image.OriginalKey || callOrder[1] != "presign:"+image.OriginalKey {
		t.Fatalf("expected head before presign, got %+v", callOrder)
	}

	callOrder = nil
	storageBackend.heads = nil
	storageBackend.presigns = nil
	data, err = uc.CreateURL(auth.WithAccountID(context.Background(), 7), video.ID, "cover")
	if err != nil {
		t.Fatalf("create cover url: %v", err)
	}
	if data == nil || data.Usage != "cover" || data.Url == "" {
		t.Fatalf("unexpected video create url reply: %+v", data)
	}
	if len(storageBackend.presigns) != 1 || storageBackend.presigns[0].key != video.CoverKey {
		t.Fatalf("unexpected video presign call: %+v", storageBackend.presigns)
	}

	_, err = uc.CreateURL(auth.WithAccountID(context.Background(), 7), image.ID, "secret")
	if httpErrors.FromError(err) == nil || httpErrors.FromError(err).Code != httpErrors.ErrInvalidMedia.Code {
		t.Fatalf("expected invalid usage error, got %v", err)
	}
}

func TestMediaUsecaseCreateURLAllowsOwnerToPreviewDeletedMedia(t *testing.T) {
	deleted := &Media{
		ID:               21,
		OwnerID:          7,
		EventID:          33,
		OriginalKey:      "deleted-original-key",
		ThumbnailKey:     "deleted-thumbnail-key",
		MediaType:        MediaTypeImage,
		ProcessingStatus: MediaProcessingStatusReady,
		DeletedAt:        timePtr(time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)),
	}
	mediaRepo := &mediaRepoFake{
		getByIDFn: func(context.Context, int32, int32) (*Media, error) { return nil, nil },
		getDeletedByIDFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
			if ownerID != 7 || id != deleted.ID {
				t.Fatalf("unexpected deleted media lookup: owner=%d id=%d", ownerID, id)
			}
			return deleted, nil
		},
	}
	storageBackend := &mediaStorageFake{
		headFn: func(_ context.Context, key string) (*storage.ObjectInfo, error) {
			return &storage.ObjectInfo{ObjectKey: key, SizeBytes: 1}, nil
		},
	}
	uc := newMediaUsecaseForTest(t, mediaEventRepoFake{}, &mediaUploadSessionRepoFake{}, mediaRepo, &mediaJobRepoFake{}, storageBackend)

	data, err := uc.CreateURL(auth.WithAccountID(context.Background(), 7), deleted.ID, "thumbnail")
	if err != nil {
		t.Fatalf("create deleted media url: %v", err)
	}
	if data == nil || data.Url == "" {
		t.Fatalf("unexpected deleted media url reply: %+v", data)
	}
	if len(storageBackend.presigns) != 1 || storageBackend.presigns[0].key != deleted.ThumbnailKey {
		t.Fatalf("unexpected deleted media presign: %+v", storageBackend.presigns)
	}
}

func TestMediaUsecasePermanentDeleteDeletesObjectsBeforeHardDelete(t *testing.T) {
	deleted := &Media{
		ID:               11,
		OwnerID:          7,
		EventID:          33,
		OriginalKey:      "orig-key",
		PreviewKey:       "preview-key",
		ThumbnailKey:     "",
		CoverKey:         "cover-key",
		DeletedAt:        timePtrMedia(time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)),
		UploadStatus:     MediaUploadStatusConfirmed,
		ProcessingStatus: MediaProcessingStatusFailed,
	}
	var hardDeleteCalled bool
	mediaRepo := &mediaRepoFake{
		getByIDFn: func(context.Context, int32, int32) (*Media, error) { return nil, nil },
		getDeletedByIDFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
			if ownerID == 7 && id == deleted.ID {
				return deleted, nil
			}
			return nil, nil
		},
		permanentDeleteFn: func(_ context.Context, ownerID int32, id int32) error {
			hardDeleteCalled = true
			if ownerID != 7 || id != deleted.ID {
				t.Fatalf("unexpected hard delete target: %d %d", ownerID, id)
			}
			return nil
		},
	}
	var deletedKeys []string
	storageBackend := &mediaStorageFake{
		deleteFn: func(_ context.Context, key string) error {
			deletedKeys = append(deletedKeys, key)
			return nil
		},
	}
	uc := newMediaUsecaseForTest(t,
		mediaEventRepoFake{},
		&mediaUploadSessionRepoFake{},
		mediaRepo,
		&mediaJobRepoFake{},
		storageBackend,
	)

	data, err := uc.PermanentlyDeleteMedia(auth.WithAccountID(context.Background(), 7), deleted.ID)
	if err != nil {
		t.Fatalf("permanently delete media: %v", err)
	}
	if data == nil || data.Id != deleted.ID {
		t.Fatalf("unexpected permanent delete reply: %+v", data)
	}
	if !hardDeleteCalled {
		t.Fatal("expected hard delete after successful object deletion")
	}
	if got := strings.Join(deletedKeys, ","); got != "orig-key,preview-key,cover-key" {
		t.Fatalf("unexpected delete key order: %s", got)
	}
}

func TestMediaUsecasePermanentDeleteClaimsBeforeRestoreCanRun(t *testing.T) {
	deleted := &Media{
		ID:          11,
		OwnerID:     7,
		EventID:     33,
		OriginalKey: "orig-key",
		DeletedAt:   timePtrMedia(time.Now().UTC().Add(-time.Hour)),
	}
	purging := false
	var restoreErr error
	var uc *MediaUsecase
	mediaRepo := &mediaRepoFake{
		getByIDFn:        func(context.Context, int32, int32) (*Media, error) { return nil, nil },
		getDeletedByIDFn: func(context.Context, int32, int32) (*Media, error) { return deleted, nil },
		claimPurgeFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
			if ownerID != 7 || id != deleted.ID {
				t.Fatalf("unexpected purge claim: %d %d", ownerID, id)
			}
			purging = true
			return deleted, nil
		},
		restoreFn: func(_ context.Context, _ int32, _ int32) (*Media, error) {
			if purging {
				return nil, httpErrors.E(httpErrors.ErrConflict)
			}
			return deleted, nil
		},
	}
	storageBackend := &mediaStorageFake{
		deleteFn: func(context.Context, string) error {
			_, restoreErr = uc.RestoreMedia(auth.WithAccountID(context.Background(), 7), deleted.ID)
			return nil
		},
	}
	uc = newMediaUsecaseForTest(t, mediaEventRepoFake{getFn: func(context.Context, int32, int32) (*Event, error) {
		return &Event{ID: 33, OwnerID: 7}, nil
	}}, &mediaUploadSessionRepoFake{}, mediaRepo, &mediaJobRepoFake{}, storageBackend)

	if _, err := uc.PermanentlyDeleteMedia(auth.WithAccountID(context.Background(), 7), deleted.ID); err != nil {
		t.Fatalf("permanently delete media: %v", err)
	}
	if httpErr := httpErrors.FromError(restoreErr); httpErr == nil || httpErr.Code != httpErrors.ErrConflict.Code {
		t.Fatalf("restore during purge = %v, want conflict", restoreErr)
	}
}

func TestMediaUsecasePermanentDeleteWaitsForActiveMediaJob(t *testing.T) {
	deleted := &Media{ID: 12, OwnerID: 7, EventID: 33, OriginalKey: "original", DeletedAt: timePtrMedia(time.Now().UTC().Add(-time.Hour))}
	claimed := false
	hardDeleteCalled := false
	mediaRepo := &mediaRepoFake{
		getByIDFn:        func(context.Context, int32, int32) (*Media, error) { return nil, nil },
		getDeletedByIDFn: func(context.Context, int32, int32) (*Media, error) { return deleted, nil },
		claimPurgeFn: func(context.Context, int32, int32) (*Media, error) {
			claimed = true
			return deleted, nil
		},
		permanentDeleteFn: func(context.Context, int32, int32) error {
			hardDeleteCalled = true
			return nil
		},
	}
	storageBackend := &mediaStorageFake{deleteFn: func(context.Context, string) error {
		t.Fatal("object deletion started while a media job was active")
		return nil
	}}
	jobs := &mediaJobRepoFake{active: true}
	uc := newMediaUsecaseForTest(t, mediaEventRepoFake{}, &mediaUploadSessionRepoFake{}, mediaRepo, jobs, storageBackend)

	_, err := uc.PermanentlyDeleteMedia(auth.WithAccountID(context.Background(), 7), deleted.ID)
	if httpErr := httpErrors.FromError(err); httpErr == nil || httpErr.Code != httpErrors.ErrConflict.Code {
		t.Fatalf("expected active-job conflict, got %v", err)
	}
	if !claimed || hardDeleteCalled {
		t.Fatalf("purge claimed=%v hard delete called=%v", claimed, hardDeleteCalled)
	}
}

func TestMediaUsecasePermanentDeleteTreatsNotFoundAsSuccessAndStopsOnOtherErrors(t *testing.T) {
	deleted := &Media{
		ID:               11,
		OwnerID:          7,
		EventID:          33,
		OriginalKey:      "orig-key",
		PreviewKey:       "preview-key",
		ThumbnailKey:     "thumb-key",
		CoverKey:         "cover-key",
		DeletedAt:        timePtrMedia(time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)),
		UploadStatus:     MediaUploadStatusConfirmed,
		ProcessingStatus: MediaProcessingStatusFailed,
	}
	t.Run("notfound-is-idempotent", func(t *testing.T) {
		hardDeleteCalled := false
		mediaRepo := &mediaRepoFake{
			getByIDFn: func(context.Context, int32, int32) (*Media, error) { return nil, nil },
			getDeletedByIDFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
				if ownerID == 7 && id == deleted.ID {
					return deleted, nil
				}
				return nil, nil
			},
			permanentDeleteFn: func(context.Context, int32, int32) error {
				hardDeleteCalled = true
				return nil
			},
		}
		storageBackend := &mediaStorageFake{
			deleteFn: func(context.Context, string) error {
				return httpErrors.E(httpErrors.ErrNotFound)
			},
		}
		uc := newMediaUsecaseForTest(t, mediaEventRepoFake{}, &mediaUploadSessionRepoFake{}, mediaRepo, &mediaJobRepoFake{}, storageBackend)

		if _, err := uc.PermanentlyDeleteMedia(auth.WithAccountID(context.Background(), 7), deleted.ID); err != nil {
			t.Fatalf("permanently delete with notfound: %v", err)
		}
		if !hardDeleteCalled {
			t.Fatal("expected hard delete after notfound deletes")
		}
	})

	t.Run("other-errors-abort-before-hard-delete", func(t *testing.T) {
		hardDeleteCalled := false
		mediaRepo := &mediaRepoFake{
			getByIDFn: func(context.Context, int32, int32) (*Media, error) { return nil, nil },
			getDeletedByIDFn: func(_ context.Context, ownerID int32, id int32) (*Media, error) {
				if ownerID == 7 && id == deleted.ID {
					return deleted, nil
				}
				return nil, nil
			},
			permanentDeleteFn: func(context.Context, int32, int32) error {
				hardDeleteCalled = true
				return nil
			},
		}
		storageBackend := &mediaStorageFake{
			deleteFn: func(_ context.Context, key string) error {
				if key == deleted.PreviewKey {
					return errors.New("cos boom")
				}
				return nil
			},
		}
		uc := newMediaUsecaseForTest(t, mediaEventRepoFake{}, &mediaUploadSessionRepoFake{}, mediaRepo, &mediaJobRepoFake{}, storageBackend)

		_, err := uc.PermanentlyDeleteMedia(auth.WithAccountID(context.Background(), 7), deleted.ID)
		if err == nil {
			t.Fatal("expected error from storage failure")
		}
		if httpErr := httpErrors.FromError(err); httpErr == nil || httpErr.Code != httpErrors.ErrDependencyUnavailable.Code {
			t.Fatalf("expected dependency error, got %+v", err)
		}
		if hardDeleteCalled {
			t.Fatal("expected hard delete to be skipped on storage failure")
		}
	})
}

func (r mediaEventRepoFake) SetCover(context.Context, int32, int32, int32) (*Event, error) {
	return nil, nil
}
