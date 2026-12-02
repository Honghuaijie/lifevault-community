package data

import (
	"context"
	"io"
	"testing"
	"time"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/paging"

	"github.com/go-kratos/kratos/v2/log"
)

func TestUploadExpiryAndEventRecycleMySQL(t *testing.T) {
	repos := newEventTestRepos(t)
	if err := repos.data.db.AutoMigrate(&Media{}, &MediaProcessingJob{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	plan := createEventTestPlan(t, repos.planRepo, 7, "Recycle")
	event := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Old event", "")
	uploads := NewMediaUploadSessionRepo(repos.data, log.NewStdLogger(io.Discard)).(*MediaUploadSessionRepo)
	old := time.Now().UTC().Add(-time.Hour)
	issued := &biz.MediaUploadSession{ID: "expired-upload-test", OwnerID: 7, EventID: event.ID, ObjectKey: "prefix/expired", OriginalName: "a.jpg", MimeType: "image/jpeg", MediaType: "image", SizeBytes: 1, Fingerprint: "fingerprint", Status: biz.MediaUploadSessionStatusIssued, ExpiresAt: old}
	if _, err := uploads.Create(ctx, issued); err != nil {
		t.Fatal(err)
	}
	if _, err := uploads.ConfirmIssued(ctx, 7, issued.ID, time.Now().UTC()); err == nil {
		t.Fatal("expired grant was confirmed")
	}
	candidates, err := uploads.ListCleanupCandidates(ctx, 10)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("candidates=%d err=%v", len(candidates), err)
	}
	claimed, err := uploads.ExpireIssued(ctx, issued.ID)
	if err != nil || !claimed {
		t.Fatalf("claimed=%v err=%v", claimed, err)
	}
	if err := repos.eventRepo.SoftDelete(ctx, 7, event.ID, time.Now().UTC().Add(-31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := repos.eventRepo.PurgeDueEvent(ctx, 7, event.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := repos.eventRepo.GetDeletedByID(ctx, 7, event.ID); err != nil || got != nil {
		t.Fatalf("event after purge=%v err=%v", got, err)
	}
	got, err := uploads.GetByID(ctx, 7, issued.ID)
	if err != nil || got == nil || got.EventID != 0 || got.Status != biz.MediaUploadSessionStatusCancelled {
		t.Fatalf("detached upload=%+v err=%v", got, err)
	}
	if err := uploads.DeleteCleaned(ctx, issued.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := uploads.GetByID(ctx, 7, issued.ID); err != nil || got != nil {
		t.Fatalf("cleaned upload=%v err=%v", got, err)
	}
}

func TestPlanCursorPaginationMySQL(t *testing.T) {
	repos := newPlanTestRepos(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if _, err := repos.planRepo.Create(ctx, 7, &biz.Plan{Name: "Paged plan" + string(rune('A'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	pageCtx, err := paging.With(ctx, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := repos.planRepo.List(pageCtx, 7)
	if err != nil {
		t.Fatal(err)
	}
	first, token := paging.Trim(pageCtx, first, func(plan *biz.Plan) (time.Time, int32) { return plan.UpdatedAt, plan.ID })
	if len(first) != 1 || token == "" {
		t.Fatalf("first page=%d token=%q", len(first), token)
	}
	pageCtx, err = paging.With(ctx, 1, token)
	if err != nil {
		t.Fatal(err)
	}
	second, err := repos.planRepo.List(pageCtx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) == 0 || second[0].ID == first[0].ID {
		t.Fatalf("cursor did not advance: first=%+v second=%+v", first, second)
	}
}

func TestMaintenanceCandidatePagesAdvancePastEarlierRowsMySQL(t *testing.T) {
	repos := newMediaTestRepos(t)
	ctx := context.Background()
	old := time.Now().UTC().Add(-31 * 24 * time.Hour)
	firstEvent := createMediaTestEvent(t, repos, 7, "First")
	secondEvent := createMediaTestEvent(t, repos, 8, "Second")
	firstMedia := createMediaRecord(t, repos.mediaRepo, 7, firstEvent.ID, "page-first", &old, &old)
	secondMedia := createMediaRecord(t, repos.mediaRepo, 8, secondEvent.ID, "page-second", &old, &old)
	mediaPage, err := repos.mediaRepo.ListPurgeDuePage(ctx, time.Now().UTC(), 0, 1)
	if err != nil || len(mediaPage) != 1 || mediaPage[0].ID != firstMedia.ID {
		t.Fatalf("first media page=%+v err=%v", mediaPage, err)
	}
	mediaPage, err = repos.mediaRepo.ListPurgeDuePage(ctx, time.Now().UTC(), firstMedia.ID, 1)
	if err != nil || len(mediaPage) != 1 || mediaPage[0].ID != secondMedia.ID {
		t.Fatalf("second media page=%+v err=%v", mediaPage, err)
	}

	createMediaUploadSessionRecord(t, repos.sessionRepo, 7, firstEvent.ID, "page-upload-a", biz.MediaUploadSessionStatusCancelled, old)
	createMediaUploadSessionRecord(t, repos.sessionRepo, 8, secondEvent.ID, "page-upload-b", biz.MediaUploadSessionStatusCancelled, old)
	uploadPage, err := repos.sessionRepo.ListCleanupCandidatesPage(ctx, "", 1)
	if err != nil || len(uploadPage) != 1 || uploadPage[0].ID != "page-upload-a" {
		t.Fatalf("first upload page=%+v err=%v", uploadPage, err)
	}
	uploadPage, err = repos.sessionRepo.ListCleanupCandidatesPage(ctx, "page-upload-a", 1)
	if err != nil || len(uploadPage) != 1 || uploadPage[0].ID != "page-upload-b" {
		t.Fatalf("second upload page=%+v err=%v", uploadPage, err)
	}

	firstEmpty := createMediaTestEvent(t, repos, 7, "Empty first")
	secondEmpty := createMediaTestEvent(t, repos, 8, "Empty second")
	for _, event := range []*biz.Event{firstEmpty, secondEmpty} {
		if err := repos.eventRepo.SoftDelete(ctx, event.OwnerID, event.ID, old); err != nil {
			t.Fatal(err)
		}
	}
	eventPage, err := repos.eventRepo.ListDueDeletedEventsPage(ctx, 0, 1)
	if err != nil || len(eventPage) != 1 || eventPage[0].ID != firstEmpty.ID {
		t.Fatalf("first event page=%+v err=%v", eventPage, err)
	}
	eventPage, err = repos.eventRepo.ListDueDeletedEventsPage(ctx, firstEmpty.ID, 1)
	if err != nil || len(eventPage) != 1 || eventPage[0].ID != secondEmpty.ID {
		t.Fatalf("second event page=%+v err=%v", eventPage, err)
	}
}
