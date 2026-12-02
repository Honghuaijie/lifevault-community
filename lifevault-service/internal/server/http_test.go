package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	stdhttp "net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	authpkg "lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/service"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
	"google.golang.org/protobuf/types/known/durationpb"
)

const testJWTSecret = "server-test-secret-at-least-32-bytes"

type fakeTx struct{}

func (fakeTx) ExecTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

// serverMediaUsecaseFake supplies the minimum media responses needed to verify
// route registration and the transport/auth boundary without reaching COS.
type serverMediaUsecaseFake struct {
	listFn func(context.Context, int32) (*v1.ListMediaReply_Data, error)
	getFn  func(context.Context, int32) (*v1.GetMediaReply_Data, error)
}

func (f serverMediaUsecaseFake) PrepareUpload(context.Context, *biz.PrepareUploadInput) (*v1.PrepareUploadReply_Data, error) {
	return nil, nil
}

func (f serverMediaUsecaseFake) ConfirmUpload(context.Context, *biz.ConfirmUploadInput) (*v1.ConfirmUploadReply_Data, error) {
	return nil, nil
}

func (f serverMediaUsecaseFake) ListMedia(ctx context.Context, eventID int32) (*v1.ListMediaReply_Data, error) {
	if f.listFn != nil {
		return f.listFn(ctx, eventID)
	}
	return &v1.ListMediaReply_Data{}, nil
}

func (f serverMediaUsecaseFake) GetMedia(ctx context.Context, id int32) (*v1.GetMediaReply_Data, error) {
	if f.getFn != nil {
		return f.getFn(ctx, id)
	}
	return nil, httpErrors.E(httpErrors.ErrNotFound)
}

func (f serverMediaUsecaseFake) CreateURL(context.Context, int32, string) (*v1.CreateURLReply_Data, error) {
	return nil, nil
}

func (f serverMediaUsecaseFake) DeleteMedia(context.Context, int32) (*v1.DeleteMediaReply_Data, error) {
	return nil, nil
}

func (f serverMediaUsecaseFake) BatchDeleteMedia(context.Context, []int32) (*v1.BatchDeleteMediaReply_Data, error) {
	return nil, nil
}

func (f serverMediaUsecaseFake) ListDeletedMedia(context.Context, int32) (*v1.ListDeletedMediaReply_Data, error) {
	return nil, nil
}

func (f serverMediaUsecaseFake) RestoreMedia(context.Context, int32) (*v1.RestoreMediaReply_Data, error) {
	return nil, nil
}

func (f serverMediaUsecaseFake) PermanentlyDeleteMedia(context.Context, int32) (*v1.PermanentlyDeleteMediaReply_Data, error) {
	return nil, nil
}

func (f serverMediaUsecaseFake) RetryProcessing(context.Context, int32) (*v1.RetryProcessingReply_Data, error) {
	return nil, nil
}

type fakeActiveAccountChecker struct{}

func (fakeActiveAccountChecker) CheckActiveAccount(context.Context, int32) error {
	return nil
}

func (fakeActiveAccountChecker) CheckActiveAccessToken(context.Context, int32, string, uint64) error {
	return nil
}

type memoryState struct {
	nextAccountID int32
	nextSessionID int32
	nextPlanID    int32
	nextEventID   int32
	accounts      map[int32]*biz.Account
	accountIDs    map[string]int32
	sessions      map[int32]*biz.Session
	plans         map[int32]*biz.Plan
	events        map[int32]*biz.Event
}

type mediaSessionRepoStub struct {
	created *biz.MediaUploadSession
}

func (r *mediaSessionRepoStub) Create(_ context.Context, session *biz.MediaUploadSession) (*biz.MediaUploadSession, error) {
	if session == nil {
		return nil, nil
	}
	copied := *session
	r.created = &copied
	return &copied, nil
}

func (r *mediaSessionRepoStub) GetByID(context.Context, int32, string) (*biz.MediaUploadSession, error) {
	return nil, nil
}

func (r *mediaSessionRepoStub) ConfirmIssued(context.Context, int32, string, time.Time) (*biz.MediaUploadSession, error) {
	return nil, nil
}

type mediaRepoStub struct{}

func (mediaRepoStub) Create(context.Context, *biz.Media) (*biz.Media, error) {
	panic("unexpected media create in server http test")
}

func (mediaRepoStub) GetByID(context.Context, int32, int32) (*biz.Media, error) {
	return nil, nil
}

func (mediaRepoStub) GetDeletedByID(context.Context, int32, int32) (*biz.Media, error) {
	return nil, nil
}

func (mediaRepoStub) ClaimForPurge(context.Context, int32, int32) (*biz.Media, error) {
	return nil, nil
}

func (mediaRepoStub) ListByEvent(context.Context, int32, int32, bool) ([]*biz.Media, error) {
	return nil, nil
}

func (mediaRepoStub) FindByEventFingerprint(context.Context, int32, int32, string) (*biz.Media, error) {
	return nil, nil
}

func (mediaRepoStub) UpdateProcessing(context.Context, int32, int32, *biz.MediaProcessingPatch) (*biz.Media, error) {
	panic("unexpected media update in server http test")
}

func (mediaRepoStub) SoftDelete(context.Context, int32, int32, time.Time, time.Time) (*biz.Media, error) {
	panic("unexpected media soft delete in server http test")
}

func (mediaRepoStub) SoftDeleteBatch(context.Context, int32, []int32, time.Time, time.Time) ([]*biz.Media, error) {
	panic("unexpected media batch soft delete in server http test")
}

func (mediaRepoStub) Restore(context.Context, int32, int32) (*biz.Media, error) {
	panic("unexpected media restore in server http test")
}

func (mediaRepoStub) PermanentlyDelete(context.Context, int32, int32) error {
	panic("unexpected media permanent delete in server http test")
}

func (mediaRepoStub) ListPurgeDue(context.Context, int32, time.Time, int) ([]*biz.Media, error) {
	return nil, nil
}

func (mediaRepoStub) ListOwnersWithPurgeDue(context.Context, time.Time, int) ([]int32, error) {
	return nil, nil
}

func (mediaRepoStub) CountByEvent(context.Context, int32, int32, bool) (int64, error) {
	return 0, nil
}
func (mediaRepoStub) CountDeletedByEvent(context.Context, int32, int32) (int64, error) {
	return 0, nil
}

type mediaJobRepoStub struct{}

func (mediaJobRepoStub) CreateIfAbsent(context.Context, int32, *biz.MediaProcessingJob) (*biz.MediaProcessingJob, error) {
	panic("unexpected media job create in server http test")
}

func (mediaJobRepoStub) ResetFailedForRetry(context.Context, int32, int32, string, time.Time) (*biz.MediaProcessingJob, error) {
	panic("unexpected media job retry reset in server http test")
}

func (mediaJobRepoStub) ListByMediaID(context.Context, int32, int32) ([]*biz.MediaProcessingJob, error) {
	return nil, nil
}

func (mediaJobRepoStub) AcquireNextRunnable(context.Context, int32, time.Time, time.Duration, string) (*biz.MediaProcessingJob, error) {
	return nil, nil
}

func (mediaJobRepoStub) ListOwnersWithRunnableJobs(context.Context, time.Time, time.Duration, int) ([]int32, error) {
	return nil, nil
}

func (mediaJobRepoStub) MarkSucceeded(context.Context, int32, int32, string, time.Time) (*biz.MediaProcessingJob, error) {
	panic("unexpected media job success in server http test")
}

func (mediaJobRepoStub) MarkFailed(context.Context, int32, int32, string, string, time.Time, *time.Time) (*biz.MediaProcessingJob, error) {
	panic("unexpected media job failed in server http test")
}

type mediaStorageStub struct {
	grant     *storage.UploadGrant
	objectKey string
	sizeBytes int64
	mimeType  string
	ttl       time.Duration
}

func (s *mediaStorageStub) IssueUploadGrant(_ context.Context, objectKey string, sizeBytes int64, mimeType string, ttl time.Duration) (*storage.UploadGrant, error) {
	s.objectKey = objectKey
	s.sizeBytes = sizeBytes
	s.mimeType = mimeType
	s.ttl = ttl
	if s.grant != nil {
		copied := *s.grant
		copied.ObjectKey = objectKey
		return &copied, nil
	}
	return &storage.UploadGrant{
		TemporarySecretID:  "tmp-secret-id",
		TemporarySecretKey: "tmp-secret-key",
		SessionToken:       "tmp-session-token",
		ExpiredAt:          time.Now().UTC().Add(ttl),
		Region:             "ap-shanghai",
		Bucket:             "vault-123456",
		ObjectKey:          objectKey,
	}, nil
}

func (*mediaStorageStub) HeadObject(context.Context, string) (*storage.ObjectInfo, error) {
	panic("unexpected head object in server http test")
}

func (*mediaStorageStub) GetObject(context.Context, string) (io.ReadCloser, *storage.ObjectInfo, error) {
	panic("unexpected get object in server http test")
}

func (*mediaStorageStub) PutObject(context.Context, string, io.Reader, int64, string) (*storage.ObjectInfo, error) {
	panic("unexpected put object in server http test")
}

func (*mediaStorageStub) PresignGet(context.Context, string, time.Duration) (*storage.PresignedURL, error) {
	panic("unexpected presign in server http test")
}

func (*mediaStorageStub) DeleteObject(context.Context, string) error {
	panic("unexpected delete object in server http test")
}

type memoryAccountRepo struct {
	state *memoryState
}

func (r *memoryAccountRepo) GetByUsername(_ context.Context, username string) (*biz.Account, error) {
	id, ok := r.state.accountIDs[biz.NormalizeUsername(username)]
	if !ok {
		return nil, nil
	}
	account := r.state.accounts[id]
	if account == nil {
		return nil, nil
	}
	copied := *account
	return &copied, nil
}

func (r *memoryAccountRepo) GetByID(_ context.Context, id int32) (*biz.Account, error) {
	account := r.state.accounts[id]
	if account == nil {
		return nil, nil
	}
	copied := *account
	return &copied, nil
}

func (r *memoryAccountRepo) Create(_ context.Context, account *biz.Account) (*biz.Account, error) {
	r.state.nextAccountID++
	now := time.Now().UTC()
	created := &biz.Account{
		ID:                r.state.nextAccountID,
		Username:          biz.NormalizeUsername(account.Username),
		PasswordHash:      account.PasswordHash,
		Status:            account.Status,
		TokenVersion:      account.TokenVersion,
		PasswordChangedAt: account.PasswordChangedAt,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	r.state.accounts[created.ID] = created
	r.state.accountIDs[created.Username] = created.ID
	copied := *created
	return &copied, nil
}

func (r *memoryAccountRepo) UpdatePassword(_ context.Context, accountID int32, passwordHash string, changedAt time.Time) error {
	account := r.state.accounts[accountID]
	if account == nil {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	account.PasswordHash = passwordHash
	account.PasswordChangedAt = changedAt
	account.UpdatedAt = changedAt
	return nil
}

func (r *memoryAccountRepo) IncrementTokenVersion(_ context.Context, accountID int32) error {
	if account := r.state.accounts[accountID]; account != nil {
		account.TokenVersion++
		return nil
	}
	return httpErrors.E(httpErrors.ErrNotFound)
}

type memorySessionRepo struct {
	state *memoryState
}

func (r *memorySessionRepo) Create(_ context.Context, session *biz.Session) (*biz.Session, error) {
	r.state.nextSessionID++
	now := time.Now().UTC()
	created := &biz.Session{
		ID:           r.state.nextSessionID,
		AccountID:    session.AccountID,
		SessionKey:   session.SessionKey,
		TokenVersion: session.TokenVersion,
		TokenHash:    session.TokenHash,
		UserAgent:    session.UserAgent,
		ExpiresAt:    session.ExpiresAt,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	r.state.sessions[created.ID] = created
	copied := *created
	return &copied, nil
}

func (r *memorySessionRepo) GetActiveByTokenHash(_ context.Context, tokenHash string, now time.Time) (*biz.Session, error) {
	for _, session := range r.state.sessions {
		if session.TokenHash != tokenHash {
			continue
		}
		if session.RevokedAt != nil || !session.ExpiresAt.After(now) {
			return nil, nil
		}
		copied := *session
		return &copied, nil
	}
	return nil, nil
}

func (r *memorySessionRepo) GetActiveBySessionKey(_ context.Context, accountID int32, sessionKey string, tokenVersion uint64, now time.Time) (*biz.Session, error) {
	for _, session := range r.state.sessions {
		if session.AccountID == accountID && session.SessionKey == sessionKey && session.TokenVersion == tokenVersion && session.RevokedAt == nil && session.ExpiresAt.After(now) {
			copy := *session
			return &copy, nil
		}
	}
	return nil, nil
}

func (r *memorySessionRepo) Rotate(_ context.Context, accountID int32, oldHash string, newHash string, expiresAt time.Time) error {
	for _, session := range r.state.sessions {
		if session.AccountID != accountID || session.TokenHash != oldHash || session.RevokedAt != nil {
			continue
		}
		now := time.Now().UTC()
		revokedAt := now
		session.RevokedAt = &revokedAt
		session.UpdatedAt = now
		_, err := r.Create(context.Background(), &biz.Session{
			AccountID:    accountID,
			SessionKey:   session.SessionKey,
			TokenVersion: session.TokenVersion,
			TokenHash:    newHash,
			ExpiresAt:    expiresAt,
			UserAgent:    session.UserAgent,
		})
		return err
	}
	return httpErrors.E(httpErrors.ErrConflict)
}

func (r *memorySessionRepo) Revoke(_ context.Context, accountID int32, tokenHash string, revokedAt time.Time) error {
	for _, session := range r.state.sessions {
		if session.AccountID != accountID || session.TokenHash != tokenHash || session.RevokedAt != nil {
			continue
		}
		session.RevokedAt = &revokedAt
		session.UpdatedAt = revokedAt
		return nil
	}
	return httpErrors.E(httpErrors.ErrConflict)
}

func (r *memorySessionRepo) RevokeAll(_ context.Context, accountID int32, revokedAt time.Time) error {
	for _, session := range r.state.sessions {
		if session.AccountID != accountID || session.RevokedAt != nil {
			continue
		}
		session.RevokedAt = &revokedAt
		session.UpdatedAt = revokedAt
	}
	return nil
}

func (r *memorySessionRepo) Touch(_ context.Context, id int32, touchedAt time.Time) error {
	session := r.state.sessions[id]
	if session == nil {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	session.UpdatedAt = touchedAt
	return nil
}

type coreTestDeps struct {
	server    *httptest.Server
	accountUC *biz.AccountUsecase
}

type memoryPlanRepo struct {
	state *memoryState
}

func (r *memoryPlanRepo) Create(_ context.Context, ownerID int32, plan *biz.Plan) (*biz.Plan, error) {
	r.state.nextPlanID++
	now := time.Now().UTC()
	created := &biz.Plan{
		ID:          r.state.nextPlanID,
		OwnerID:     ownerID,
		Name:        plan.Name,
		Description: plan.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	r.state.plans[created.ID] = created
	copied := *created
	return &copied, nil
}

func (r *memoryPlanRepo) GetByID(_ context.Context, ownerID int32, id int32) (*biz.Plan, error) {
	plan := r.state.plans[id]
	if plan == nil || plan.OwnerID != ownerID {
		return nil, nil
	}
	copied := *plan
	copied.EventCount = int32(r.countActive(ownerID, id))
	return &copied, nil
}

func (r *memoryPlanRepo) List(_ context.Context, ownerID int32) ([]*biz.Plan, error) {
	items := make([]*biz.Plan, 0, len(r.state.plans))
	for _, plan := range r.state.plans {
		if plan.OwnerID != ownerID {
			continue
		}
		copied := *plan
		copied.EventCount = int32(r.countActive(ownerID, plan.ID))
		items = append(items, &copied)
	}
	return items, nil
}

func (r *memoryPlanRepo) Count(_ context.Context, ownerID int32) (int64, error) {
	var count int64
	for _, plan := range r.state.plans {
		if plan.OwnerID == ownerID {
			count++
		}
	}
	return count, nil
}

func (r *memoryPlanRepo) Update(_ context.Context, ownerID int32, plan *biz.Plan) (*biz.Plan, error) {
	existing := r.state.plans[plan.ID]
	if existing == nil || existing.OwnerID != ownerID {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	existing.Name = plan.Name
	existing.Description = plan.Description
	existing.UpdatedAt = time.Now().UTC()
	copied := *existing
	copied.EventCount = int32(r.countActive(ownerID, plan.ID))
	return &copied, nil
}

func (r *memoryPlanRepo) Touch(_ context.Context, ownerID int32, id int32, touchedAt time.Time) error {
	existing := r.state.plans[id]
	if existing == nil || existing.OwnerID != ownerID {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	existing.UpdatedAt = touchedAt
	return nil
}

func (r *memoryPlanRepo) Delete(_ context.Context, ownerID int32, id int32) error {
	existing := r.state.plans[id]
	if existing == nil || existing.OwnerID != ownerID {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	if count, _ := r.CountEvents(context.Background(), ownerID, id, true); count > 0 {
		return httpErrors.E(httpErrors.ErrPlanNotEmpty)
	}
	delete(r.state.plans, id)
	return nil
}

func (r *memoryPlanRepo) CountEvents(_ context.Context, ownerID int32, id int32, includeDeleted bool) (int64, error) {
	var count int64
	for _, event := range r.state.events {
		if event.OwnerID != ownerID || event.PlanID != id {
			continue
		}
		if !includeDeleted && event.DeletedAt != nil {
			continue
		}
		count++
	}
	return count, nil
}

func (r *memoryPlanRepo) countActive(ownerID int32, planID int32) int {
	count := 0
	for _, event := range r.state.events {
		if event.OwnerID == ownerID && event.PlanID == planID && event.DeletedAt == nil {
			count++
		}
	}
	return count
}

type memoryEventRepo struct {
	state *memoryState
}

func (r *memoryEventRepo) Create(_ context.Context, ownerID int32, event *biz.Event) (*biz.Event, error) {
	r.state.nextEventID++
	now := time.Now().UTC()
	created := &biz.Event{
		ID:        r.state.nextEventID,
		OwnerID:   ownerID,
		PlanID:    event.PlanID,
		Name:      event.Name,
		EventDate: event.EventDate,
		Location:  event.Location,
		NoteJSON:  event.NoteJSON,
		CreatedAt: now,
		UpdatedAt: now,
	}
	r.state.events[created.ID] = created
	copied := *created
	return &copied, nil
}

func (r *memoryEventRepo) GetByID(_ context.Context, ownerID int32, id int32) (*biz.Event, error) {
	event := r.state.events[id]
	if event == nil || event.OwnerID != ownerID || event.DeletedAt != nil {
		return nil, nil
	}
	copied := *event
	return &copied, nil
}

func (r *memoryEventRepo) GetDeletedByID(_ context.Context, ownerID int32, id int32) (*biz.Event, error) {
	event := r.state.events[id]
	if event == nil || event.OwnerID != ownerID || event.DeletedAt == nil {
		return nil, nil
	}
	copied := *event
	return &copied, nil
}

func (r *memoryEventRepo) ListByPlan(_ context.Context, ownerID int32, planID int32) ([]*biz.Event, error) {
	items := make([]*biz.Event, 0, len(r.state.events))
	for _, event := range r.state.events {
		if event.OwnerID != ownerID || event.PlanID != planID || event.DeletedAt != nil {
			continue
		}
		copied := *event
		items = append(items, &copied)
	}
	return items, nil
}

func (r *memoryEventRepo) ListDeleted(_ context.Context, ownerID int32) ([]*biz.Event, error) {
	items := make([]*biz.Event, 0, len(r.state.events))
	for _, event := range r.state.events {
		if event.OwnerID != ownerID || event.DeletedAt == nil {
			continue
		}
		copied := *event
		items = append(items, &copied)
	}
	return items, nil
}

func (r *memoryEventRepo) CountDeleted(_ context.Context, ownerID int32) (int64, error) {
	var count int64
	for _, event := range r.state.events {
		if event.OwnerID == ownerID && event.DeletedAt != nil {
			count++
		}
	}
	return count, nil
}

func (r *memoryEventRepo) Update(_ context.Context, ownerID int32, event *biz.Event) (*biz.Event, error) {
	existing := r.state.events[event.ID]
	if existing == nil || existing.OwnerID != ownerID || existing.DeletedAt != nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	existing.Name = event.Name
	existing.EventDate = event.EventDate
	existing.Location = event.Location
	existing.NoteJSON = event.NoteJSON
	existing.UpdatedAt = time.Now().UTC()
	copied := *existing
	return &copied, nil
}

func (r *memoryEventRepo) Move(_ context.Context, ownerID int32, id int32, targetPlanID int32) (*biz.Event, error) {
	existing := r.state.events[id]
	if existing == nil || existing.OwnerID != ownerID || existing.DeletedAt != nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	existing.PlanID = targetPlanID
	existing.UpdatedAt = time.Now().UTC()
	copied := *existing
	return &copied, nil
}

func (r *memoryEventRepo) SoftDelete(_ context.Context, ownerID int32, id int32, deletedAt time.Time) error {
	existing := r.state.events[id]
	if existing == nil || existing.OwnerID != ownerID || existing.DeletedAt != nil {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	existing.DeletedAt = &deletedAt
	return nil
}

func (r *memoryEventRepo) Restore(_ context.Context, ownerID int32, id int32) (*biz.Event, error) {
	existing := r.state.events[id]
	if existing == nil || existing.OwnerID != ownerID || existing.DeletedAt == nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	existing.DeletedAt = nil
	existing.UpdatedAt = time.Now().UTC()
	copied := *existing
	return &copied, nil
}

func (r *memoryEventRepo) PermanentlyDelete(_ context.Context, ownerID int32, id int32) error {
	existing := r.state.events[id]
	if existing == nil || existing.OwnerID != ownerID || existing.DeletedAt == nil {
		return httpErrors.E(httpErrors.ErrNotFound)
	}
	delete(r.state.events, id)
	return nil
}

func newCoreHTTPServer(t *testing.T) *coreTestDeps {
	t.Helper()
	state := &memoryState{
		accounts:   map[int32]*biz.Account{},
		accountIDs: map[string]int32{},
		sessions:   map[int32]*biz.Session{},
		plans:      map[int32]*biz.Plan{},
		events:     map[int32]*biz.Event{},
	}
	logger := log.NewStdLogger(io.Discard)
	accountRepo := &memoryAccountRepo{state: state}
	sessionRepo := &memorySessionRepo{state: state}
	planRepo := &memoryPlanRepo{state: state}
	eventRepo := &memoryEventRepo{state: state}
	authConf := &conf.Auth{JwtSecret: testJWTSecret}
	accountUC := biz.NewAccountUsecase(accountRepo, sessionRepo, fakeTx{}, logger)
	authUC := biz.NewAuthUsecase(accountRepo, sessionRepo, fakeTx{}, biz.NewAuthOptions(authConf), logger)
	authSvc := service.NewAuthService(authUC, authConf)
	planSvc := service.NewPlanService(biz.NewPlanUsecase(planRepo, logger))
	eventSvc := service.NewEventService(biz.NewEventUsecase(eventRepo, planRepo, fakeTx{}, logger))
	mediaSvc := service.NewMediaService(serverMediaUsecaseFake{})
	srv := NewHTTPServer(nil, authConf, authUC, authSvc, planSvc, eventSvc, mediaSvc, logger)
	return &coreTestDeps{
		server:    httptest.NewServer(srv),
		accountUC: accountUC,
	}
}

func newAuthedPlanEventServer(t *testing.T) *httptest.Server {
	t.Helper()
	state := &memoryState{
		plans:  map[int32]*biz.Plan{},
		events: map[int32]*biz.Event{},
	}
	logger := log.NewStdLogger(io.Discard)
	planRepo := &memoryPlanRepo{state: state}
	eventRepo := &memoryEventRepo{state: state}
	authConf := &conf.Auth{JwtSecret: testJWTSecret}
	authSvc := service.NewAuthService(nil, authConf)
	planSvc := service.NewPlanService(biz.NewPlanUsecase(planRepo, logger))
	eventSvc := service.NewEventService(biz.NewEventUsecase(eventRepo, planRepo, fakeTx{}, logger))
	mediaSvc := service.NewMediaService(serverMediaUsecaseFake{})
	srv := NewHTTPServer(nil, authConf, fakeActiveAccountChecker{}, authSvc, planSvc, eventSvc, mediaSvc, logger)
	return httptest.NewServer(srv)
}

func newMediaHTTPServer(t *testing.T, serverConf *conf.Server, eventOwnerID int32) *httptest.Server {
	t.Helper()
	state := &memoryState{
		plans:  map[int32]*biz.Plan{},
		events: map[int32]*biz.Event{},
	}
	eventDate, err := time.Parse(time.DateOnly, "2026-09-01")
	if err != nil {
		t.Fatalf("parse event date: %v", err)
	}
	state.events[1] = &biz.Event{
		ID:        1,
		OwnerID:   eventOwnerID,
		PlanID:    1,
		Name:      "Memory Lane",
		EventDate: eventDate,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	logger := log.NewStdLogger(io.Discard)
	planRepo := &memoryPlanRepo{state: state}
	eventRepo := &memoryEventRepo{state: state}
	authConf := &conf.Auth{JwtSecret: testJWTSecret}
	authSvc := service.NewAuthService(nil, authConf)
	planSvc := service.NewPlanService(biz.NewPlanUsecase(planRepo, logger))
	eventSvc := service.NewEventService(biz.NewEventUsecase(eventRepo, planRepo, fakeTx{}, logger))
	mediaSvc := service.NewMediaService(biz.NewMediaUsecase(
		eventRepo,
		&mediaSessionRepoStub{},
		mediaRepoStub{},
		mediaJobRepoStub{},
		fakeTx{},
		&mediaStorageStub{},
		&conf.Storage{Cos: &conf.Storage_COS{
			SecretId:     "permanent-secret-id",
			SecretKey:    "permanent-secret-key",
			Region:       "ap-shanghai",
			Bucket:       "vault-123456",
			AppId:        "123456",
			ObjectPrefix: "lifevault/dev",
			UploadTtl:    durationpb.New(15 * time.Minute),
			UrlTtl:       durationpb.New(5 * time.Minute),
		}},
		logger,
	))
	srv := NewHTTPServer(serverConf, authConf, fakeActiveAccountChecker{}, authSvc, planSvc, eventSvc, mediaSvc, logger)
	return httptest.NewServer(srv)
}

func authCookieForTest(t *testing.T) *stdhttp.Cookie {
	t.Helper()
	token, err := authpkg.GenerateJWT(testJWTSecret, authpkg.JWTClaims{
		AccountID:    7,
		SessionKey:   "http-test-session",
		TokenVersion: 1,
		ExpiresAt:    time.Now().Add(time.Hour).Unix(),
	}, time.Hour)
	if err != nil {
		t.Fatalf("generate jwt: %v", err)
	}
	return &stdhttp.Cookie{Name: service.AccessCookieName, Value: token}
}

func doJSONRequest(t *testing.T, client *stdhttp.Client, method string, url string, body string) (*stdhttp.Response, map[string]interface{}) {
	t.Helper()
	var payload io.Reader
	if body != "" {
		payload = bytes.NewBufferString(body)
	}
	req, err := stdhttp.NewRequest(method, url, payload)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	result := map[string]interface{}{}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode body %s: %v", string(raw), err)
	}
	return resp, result
}

func doAuthedJSONRequest(t *testing.T, client *stdhttp.Client, method string, url string, body string) (*stdhttp.Response, map[string]interface{}) {
	t.Helper()
	var payload io.Reader
	if body != "" {
		payload = bytes.NewBufferString(body)
	}
	req, err := stdhttp.NewRequest(method, url, payload)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(authCookieForTest(t))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	result := map[string]interface{}{}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode body %s: %v", string(raw), err)
	}
	return resp, result
}

func doAuthedJSONRequestWithRaw(t *testing.T, client *stdhttp.Client, method string, url string, body string) (*stdhttp.Response, map[string]interface{}, []byte) {
	t.Helper()
	var payload io.Reader
	if body != "" {
		payload = bytes.NewBufferString(body)
	}
	req, err := stdhttp.NewRequest(method, url, payload)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(authCookieForTest(t))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	result := map[string]interface{}{}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode body %s: %v", string(raw), err)
	}
	return resp, result, raw
}

func provisionAccount(t *testing.T, uc *biz.AccountUsecase, username string, password string) {
	t.Helper()
	hash, err := authpkg.HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := uc.SetPassword(context.Background(), username, hash, time.Now().UTC()); err != nil {
		t.Fatalf("set password: %v", err)
	}
}

func TestHTTPHealth_Success(t *testing.T) {
	deps := newCoreHTTPServer(t)
	defer deps.server.Close()

	resp, err := stdhttp.Get(deps.server.URL + "/health")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read response body: %v", err)
	}

	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("unexpected status code: got %d want %d", resp.StatusCode, stdhttp.StatusOK)
	}
	if !strings.Contains(string(respBody), `"status":"ok"`) {
		t.Fatalf("expected health response body, got %s", string(respBody))
	}
}

func TestHTTPCoreJourney(t *testing.T) {
	deps := newCoreHTTPServer(t)
	defer deps.server.Close()
	provisionAccount(t, deps.accountUC, "owner", "owner-pass-123")

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("new cookie jar: %v", err)
	}
	client := deps.server.Client()
	client.Jar = jar

	resp, body := doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/public/auth/login", `{"username":"owner","password":"owner-pass-123"}`)
	if resp.StatusCode != stdhttp.StatusOK || int(body["code"].(float64)) != 0 {
		t.Fatalf("login failed: status=%d body=%v", resp.StatusCode, body)
	}
	if len(client.Jar.Cookies(resp.Request.URL)) == 0 {
		t.Fatal("expected auth cookies after login")
	}

	resp, body = doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/user/plans/create", `{"name":"Trips","description":"mountains"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("create source plan failed: status=%d body=%v", resp.StatusCode, body)
	}
	sourcePlanID := int(body["data"].(map[string]interface{})["plan"].(map[string]interface{})["id"].(float64))

	resp, body = doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/user/plans/create", `{"name":"Ideas","description":"moved"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("create target plan failed: status=%d body=%v", resp.StatusCode, body)
	}
	targetPlanID := int(body["data"].(map[string]interface{})["plan"].(map[string]interface{})["id"].(float64))

	resp, body = doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/user/events/create", `{"plan_id":1,"name":"Huangshan","event_date":"2026-09-01","location":"Anhui","note_json":"{\"type\":\"doc\",\"content\":[]}"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("create event failed: status=%d body=%v", resp.StatusCode, body)
	}
	eventID := int(body["data"].(map[string]interface{})["event"].(map[string]interface{})["id"].(float64))
	if sourcePlanID != 1 || targetPlanID != 2 || eventID != 1 {
		t.Fatalf("unexpected ids: source=%d target=%d event=%d", sourcePlanID, targetPlanID, eventID)
	}

	resp, body = doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/user/events/update", `{"id":1,"name":"Huangshan Updated","event_date":"2026-09-02","location":"Hefei","note_json":"{\"type\":\"doc\",\"content\":[{\"type\":\"paragraph\",\"content\":[{\"type\":\"text\",\"text\":\"updated note\"}]}]}"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("update event failed: status=%d body=%v", resp.StatusCode, body)
	}
	updatedEvent := body["data"].(map[string]interface{})["event"].(map[string]interface{})
	if updatedEvent["noteJson"].(string) == "" || updatedEvent["name"].(string) != "Huangshan Updated" {
		t.Fatalf("unexpected updated event body: %v", updatedEvent)
	}

	resp, body = doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/user/events/move", `{"id":1,"target_plan_id":2}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("move event failed: status=%d body=%v", resp.StatusCode, body)
	}
	if int(body["data"].(map[string]interface{})["event"].(map[string]interface{})["planId"].(float64)) != targetPlanID {
		t.Fatalf("unexpected move body: %v", body)
	}

	resp, body = doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/user/events/delete", `{"id":1}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("delete event failed: status=%d body=%v", resp.StatusCode, body)
	}

	resp, body = doJSONRequest(t, client, stdhttp.MethodGet, deps.server.URL+"/v1/user/events/deletedList", "")
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("list deleted events failed: status=%d body=%v", resp.StatusCode, body)
	}
	deletedItems := body["data"].(map[string]interface{})["items"].([]interface{})
	if len(deletedItems) != 1 {
		t.Fatalf("unexpected deleted list body: %v", body)
	}

	resp, body = doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/user/events/restore", `{"id":1}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("restore event failed: status=%d body=%v", resp.StatusCode, body)
	}
	if int(body["data"].(map[string]interface{})["event"].(map[string]interface{})["planId"].(float64)) != targetPlanID {
		t.Fatalf("unexpected restore body: %v", body)
	}

	resp, body = doJSONRequest(t, client, stdhttp.MethodPost, deps.server.URL+"/v1/user/auth/logout", `{}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("logout failed: status=%d body=%v", resp.StatusCode, body)
	}

	resp, body = doJSONRequest(t, client, stdhttp.MethodGet, deps.server.URL+"/v1/user/account/get", "")
	if resp.StatusCode != stdhttp.StatusUnauthorized {
		t.Fatalf("private route after logout should be 401: status=%d body=%v", resp.StatusCode, body)
	}
	if int(body["code"].(float64)) != httpErrors.ErrMissingToken.Code {
		t.Fatalf("expected ErrMissingToken after logout, got %v", body)
	}
}

func TestHTTPPlanDeleteBlockedUntilDeletedEventIsPermanentlyRemoved(t *testing.T) {
	ts := newAuthedPlanEventServer(t)
	defer ts.Close()
	client := ts.Client()

	resp, body := doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/plans/create", `{"name":"Trips","description":"mountains"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("create plan status: got %d body=%v", resp.StatusCode, body)
	}
	planID := int(body["data"].(map[string]interface{})["plan"].(map[string]interface{})["id"].(float64))

	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/events/create", `{"plan_id":1,"name":"Huangshan","event_date":"2026-09-01"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("create event status: got %d body=%v", resp.StatusCode, body)
	}
	eventID := int(body["data"].(map[string]interface{})["event"].(map[string]interface{})["id"].(float64))
	if planID != 1 || eventID != 1 {
		t.Fatalf("unexpected ids: plan=%d event=%d", planID, eventID)
	}

	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/events/delete", `{"id":1}`)
	if resp.StatusCode != stdhttp.StatusOK || int(body["code"].(float64)) != 0 {
		t.Fatalf("delete event failed: status=%d body=%v", resp.StatusCode, body)
	}

	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/plans/delete", `{"id":1}`)
	if resp.StatusCode != stdhttp.StatusConflict {
		t.Fatalf("delete plan status: got %d body=%v", resp.StatusCode, body)
	}
	if int(body["code"].(float64)) != httpErrors.ErrPlanNotEmpty.Code {
		t.Fatalf("expected ErrPlanNotEmpty, got body=%v", body)
	}

	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/events/permanentlyDelete", `{"id":1}`)
	if resp.StatusCode != stdhttp.StatusOK || int(body["code"].(float64)) != 0 {
		t.Fatalf("permanently delete event failed: status=%d body=%v", resp.StatusCode, body)
	}

	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/plans/delete", `{"id":1}`)
	if resp.StatusCode != stdhttp.StatusOK || int(body["code"].(float64)) != 0 {
		t.Fatalf("delete plan after permanent delete failed: status=%d body=%v", resp.StatusCode, body)
	}
	if int(body["data"].(map[string]interface{})["id"].(float64)) != 1 {
		t.Fatalf("unexpected delete plan body: %v", body)
	}
}

func TestHTTPMediaPrepareUploadRequiresAuth(t *testing.T) {
	ts := newMediaHTTPServer(t, nil, 7)
	defer ts.Close()

	resp, body := doJSONRequest(t, ts.Client(), stdhttp.MethodPost, ts.URL+"/v1/user/media/prepareUpload", `{"event_id":1,"original_name":"cover.jpg","mime_type":"image/jpeg","size_bytes":12,"fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
	if resp.StatusCode != stdhttp.StatusUnauthorized {
		t.Fatalf("prepare upload without auth should be 401: status=%d body=%v", resp.StatusCode, body)
	}
	if int(body["code"].(float64)) != httpErrors.ErrMissingToken.Code {
		t.Fatalf("expected ErrMissingToken, got body=%v", body)
	}
}

func TestHTTPMediaPrepareUploadReturnsStableValidationAndOwnershipErrors(t *testing.T) {
	ts := newMediaHTTPServer(t, nil, 8)
	defer ts.Close()
	client := ts.Client()

	resp, body := doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/media/prepareUpload", `{}`)
	if resp.StatusCode != stdhttp.StatusBadRequest {
		t.Fatalf("invalid media request should be 400: status=%d body=%v", resp.StatusCode, body)
	}
	if int(body["code"].(float64)) != httpErrors.ErrInvalidID.Code {
		t.Fatalf("expected ErrInvalidID, got body=%v", body)
	}

	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/media/prepareUpload", `{"event_id":1,"original_name":"cover.jpg","mime_type":"image/jpeg","size_bytes":12,"fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
	if resp.StatusCode != stdhttp.StatusNotFound {
		t.Fatalf("cross-owner media request should be 404: status=%d body=%v", resp.StatusCode, body)
	}
	if int(body["code"].(float64)) != httpErrors.ErrNotFound.Code {
		t.Fatalf("expected ErrNotFound for cross-owner media request, got body=%v", body)
	}
}

func TestHTTPMediaPrepareUploadSuccessAndCORS(t *testing.T) {
	ts := newMediaHTTPServer(t, &conf.Server{Http: &conf.Server_HTTP{AllowedOrigins: []string{"http://localhost:5173"}}}, 7)
	defer ts.Close()
	client := ts.Client()

	resp, body, raw := doAuthedJSONRequestWithRaw(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/media/prepareUpload", `{"event_id":1,"original_name":"封面 01.JPG","mime_type":"image/jpeg","size_bytes":12,"fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("prepare upload success status=%d body=%v", resp.StatusCode, body)
	}
	if int(body["code"].(float64)) != 0 {
		t.Fatalf("unexpected media success code: %v", body)
	}
	data := body["data"].(map[string]interface{})
	if data["uploadId"].(string) == "" || data["objectKey"].(string) == "" {
		t.Fatalf("expected uploadId/objectKey in success body: %v", body)
	}
	credential := data["credential"].(map[string]interface{})
	if credential["temporarySecretId"].(string) == "" || credential["temporarySecretKey"].(string) == "" || credential["sessionToken"].(string) == "" {
		t.Fatalf("expected temporary credential fields: %v", body)
	}
	for _, sentinel := range []string{"permanent-secret-id", "permanent-secret-key"} {
		if strings.Contains(string(raw), sentinel) {
			t.Fatalf("response leaked permanent credential %q: %s", sentinel, string(raw))
		}
	}

	req, err := stdhttp.NewRequest(stdhttp.MethodOptions, ts.URL+"/v1/user/media/prepareUpload", nil)
	if err != nil {
		t.Fatalf("new options request: %v", err)
	}
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", stdhttp.MethodPost)
	optionsResp, err := client.Do(req)
	if err != nil {
		t.Fatalf("options request failed: %v", err)
	}
	defer optionsResp.Body.Close()
	if optionsResp.Header.Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("unexpected cors origin header: %q", optionsResp.Header.Get("Access-Control-Allow-Origin"))
	}
	if optionsResp.Header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("unexpected cors credentials header: %q", optionsResp.Header.Get("Access-Control-Allow-Credentials"))
	}
}

func (r *memoryEventRepo) SetCover(ctx context.Context, ownerID, id, mediaID int32) (*biz.Event, error) {
	existing := r.state.events[id]
	if existing == nil || existing.OwnerID != ownerID || existing.DeletedAt != nil {
		return nil, httpErrors.E(httpErrors.ErrNotFound)
	}
	existing.CoverMediaID = mediaID
	existing.UpdatedAt = time.Now().UTC()
	return r.GetByID(ctx, ownerID, id)
}

func TestHTTPSetEventCoverRequiresAuthAndAcceptsCamelCaseReset(t *testing.T) {
	ts := newAuthedPlanEventServer(t)
	defer ts.Close()
	client := ts.Client()
	resp, body := doJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/events/setCover", `{"id":1,"mediaId":0}`)
	if resp.StatusCode != stdhttp.StatusUnauthorized || int(body["code"].(float64)) != httpErrors.ErrMissingToken.Code {
		t.Fatalf("cover route did not require auth: %d %+v", resp.StatusCode, body)
	}
	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/plans/create", `{"name":"plan"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("create plan: %d %+v", resp.StatusCode, body)
	}
	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/events/create", `{"planId":1,"name":"event","eventDate":"2026-10-28"}`)
	if resp.StatusCode != stdhttp.StatusOK {
		t.Fatalf("create event: %d %+v", resp.StatusCode, body)
	}
	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/events/setCover", `{"id":1,"mediaId":-1}`)
	if resp.StatusCode != stdhttp.StatusBadRequest || int(body["code"].(float64)) != httpErrors.ErrInvalidID.Code {
		t.Fatalf("negative media accepted: %d %+v", resp.StatusCode, body)
	}
	resp, body = doAuthedJSONRequest(t, client, stdhttp.MethodPost, ts.URL+"/v1/user/events/setCover", `{"id":1,"mediaId":0}`)
	if resp.StatusCode != stdhttp.StatusOK || int(body["code"].(float64)) != 0 || body["message"] != "SetEventCover success" {
		t.Fatalf("reset envelope: %d %+v", resp.StatusCode, body)
	}
	event := body["data"].(map[string]interface{})["event"].(map[string]interface{})
	if event["name"] != "event" || event["coverMediaId"] != float64(0) {
		t.Fatalf("incomplete reset JSON: %+v", event)
	}
}
