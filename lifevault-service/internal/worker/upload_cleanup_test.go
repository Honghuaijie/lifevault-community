package worker

import (
	"context"
	"errors"
	"testing"

	"lifevault-service/internal/biz"
)

type uploadCleanupRepoFake struct {
	items            []*biz.MediaUploadSession
	claim            bool
	referenced       bool
	expired, deleted int
}

func (r *uploadCleanupRepoFake) ListCleanupCandidates(context.Context, int) ([]*biz.MediaUploadSession, error) {
	return r.items, nil
}
func (r *uploadCleanupRepoFake) ListCleanupCandidatesPage(_ context.Context, afterID string, limit int) ([]*biz.MediaUploadSession, error) {
	page := make([]*biz.MediaUploadSession, 0, limit)
	for _, item := range r.items {
		if item.ID > afterID && len(page) < limit {
			page = append(page, item)
		}
	}
	return page, nil
}
func (r *uploadCleanupRepoFake) ExpireIssued(context.Context, string) (bool, error) {
	r.expired++
	return r.claim, nil
}
func (r *uploadCleanupRepoFake) IsObjectReferenced(context.Context, string) (bool, error) {
	return r.referenced, nil
}
func (r *uploadCleanupRepoFake) DeleteCleaned(context.Context, string) error { r.deleted++; return nil }

type deletingStorageFake struct {
	workerStorageFake
	deleted int
	failKey string
}

func (s *deletingStorageFake) DeleteObject(_ context.Context, key string) error {
	s.deleted++
	if key == s.failKey {
		return errors.New("temporary COS failure")
	}
	return nil
}

func TestUploadCleanupFailureDoesNotBlockNextPageAndWrapsForRetry(t *testing.T) {
	repo := &uploadCleanupRepoFake{items: []*biz.MediaUploadSession{
		{ID: "a", ObjectKey: "bad", Status: biz.MediaUploadSessionStatusCancelled},
		{ID: "b", ObjectKey: "good", Status: biz.MediaUploadSessionStatusCancelled},
	}}
	objects := &deletingStorageFake{failKey: "bad"}
	w := &UploadCleanupWorker{Sessions: repo, Objects: objects, Batch: 1}
	if err := w.RunOnce(context.Background()); err == nil {
		t.Fatal("expected first candidate failure")
	}
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatalf("later candidate blocked: %v", err)
	}
	if repo.deleted != 1 {
		t.Fatalf("successful later candidate was not removed: %d", repo.deleted)
	}
	if err := w.RunOnce(context.Background()); err == nil {
		t.Fatal("expected failed candidate to be retried after wrap")
	}
}

func TestUploadCleanupFailureDoesNotStopCurrentPage(t *testing.T) {
	repo := &uploadCleanupRepoFake{items: []*biz.MediaUploadSession{
		{ID: "a", ObjectKey: "bad", Status: biz.MediaUploadSessionStatusCancelled},
		{ID: "b", ObjectKey: "good", Status: biz.MediaUploadSessionStatusCancelled},
	}}
	w := &UploadCleanupWorker{Sessions: repo, Objects: &deletingStorageFake{failKey: "bad"}, Batch: 2}
	if err := w.RunOnce(context.Background()); err == nil {
		t.Fatal("expected failed object deletion to be reported")
	}
	if repo.deleted != 1 {
		t.Fatalf("later candidate in the same page was not cleaned: %d", repo.deleted)
	}
}

func TestUploadCleanupExpiresBeforeDeletingOrphan(t *testing.T) {
	repo := &uploadCleanupRepoFake{items: []*biz.MediaUploadSession{{ID: "u", ObjectKey: "key", Status: biz.MediaUploadSessionStatusIssued}}, claim: true}
	objects := &deletingStorageFake{}
	if err := (&UploadCleanupWorker{Sessions: repo, Objects: objects}).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if repo.expired != 1 || objects.deleted != 1 || repo.deleted != 1 {
		t.Fatalf("expired=%d object deletes=%d record deletes=%d", repo.expired, objects.deleted, repo.deleted)
	}
}

func TestUploadCleanupDoesNotDeleteReferencedOrUnclaimedObject(t *testing.T) {
	for _, tc := range []struct {
		status            string
		claim, referenced bool
		wantRecordDeletes int
	}{
		{biz.MediaUploadSessionStatusIssued, false, false, 0},
		{biz.MediaUploadSessionStatusCancelled, false, true, 1},
	} {
		repo := &uploadCleanupRepoFake{items: []*biz.MediaUploadSession{{ID: "u", ObjectKey: "key", Status: tc.status}}, claim: tc.claim, referenced: tc.referenced}
		objects := &deletingStorageFake{}
		if err := (&UploadCleanupWorker{Sessions: repo, Objects: objects}).RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if objects.deleted != 0 || repo.deleted != tc.wantRecordDeletes {
			t.Fatalf("status=%s object deletes=%d record deletes=%d", tc.status, objects.deleted, repo.deleted)
		}
	}
}
