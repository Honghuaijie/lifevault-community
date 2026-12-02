package worker

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
)

type recycleMediaRepoFake struct {
	biz.MediaRepo
	items          []*biz.Media
	owners         []int32
	permanentCalls int
}

func (f *recycleMediaRepoFake) ListOwnersWithPurgeDue(context.Context, time.Time, int) ([]int32, error) {
	return f.owners, nil
}
func (f *recycleMediaRepoFake) ListPurgeDue(context.Context, int32, time.Time, int) ([]*biz.Media, error) {
	return f.items, nil
}
func (f *recycleMediaRepoFake) ListPurgeDuePage(_ context.Context, _ time.Time, afterID int32, limit int) ([]*biz.Media, error) {
	page := make([]*biz.Media, 0, limit)
	for _, item := range f.items {
		if item.ID > afterID && len(page) < limit {
			page = append(page, item)
		}
	}
	return page, nil
}
func (f *recycleMediaRepoFake) ClaimForPurge(_ context.Context, _ int32, id int32) (*biz.Media, error) {
	for _, item := range f.items {
		if item != nil && item.ID == id {
			return item, nil
		}
	}
	return nil, nil
}
func (f *recycleMediaRepoFake) PermanentlyDelete(context.Context, int32, int32) error {
	f.permanentCalls++
	return nil
}

type recycleLeaseFake struct{ active bool }

func (f recycleLeaseFake) HasActiveMediaLease(context.Context, int32, int32) (bool, error) {
	return f.active, nil
}

type recycleEventRepoFake struct {
	items      []*biz.Event
	failID     int32
	deletedIDs []int32
}

func (f *recycleEventRepoFake) ListDueDeletedEventsPage(_ context.Context, afterID int32, limit int) ([]*biz.Event, error) {
	page := make([]*biz.Event, 0, limit)
	for _, item := range f.items {
		if item.ID > afterID && len(page) < limit {
			page = append(page, item)
		}
	}
	return page, nil
}

func (f *recycleEventRepoFake) PurgeDueEvent(_ context.Context, _ int32, id int32) error {
	if id == f.failID {
		return errors.New("temporary event purge failure")
	}
	f.deletedIDs = append(f.deletedIDs, id)
	return nil
}

type recycleStorageFake struct {
	storage.ObjectStorage
	failKey     string
	notFoundKey string
	deleted     []string
}

func (f *recycleStorageFake) DeleteObject(_ context.Context, key string) error {
	f.deleted = append(f.deleted, key)
	if key == f.notFoundKey {
		return errors.New("not found")
	}
	if key == f.failKey {
		return errors.New("temporary dependency failure")
	}
	return nil
}

func TestRecycleWorkerDeletesObjectsBeforeMetadata(t *testing.T) {
	media := &biz.Media{ID: 3, OriginalKey: "original", PreviewKey: "preview", ThumbnailKey: "thumb", CoverKey: "cover"}
	repo := &recycleMediaRepoFake{owners: []int32{7}, items: []*biz.Media{media}}
	objects := &recycleStorageFake{}
	w := NewRecycleWorker(RecycleWorkerOptions{Medias: repo, Jobs: recycleLeaseFake{}, Objects: objects, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), time.Now().UTC()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if repo.permanentCalls != 1 {
		t.Fatalf("permanent delete calls = %d, want 1", repo.permanentCalls)
	}
	if len(objects.deleted) != 4 {
		t.Fatalf("deleted objects = %v", objects.deleted)
	}
}

func TestRecycleWorkerRetainsMetadataWhenObjectDeleteFails(t *testing.T) {
	media := &biz.Media{ID: 3, OriginalKey: "original", PreviewKey: "preview"}
	repo := &recycleMediaRepoFake{owners: []int32{7}, items: []*biz.Media{media}}
	objects := &recycleStorageFake{failKey: "preview"}
	w := NewRecycleWorker(RecycleWorkerOptions{Medias: repo, Jobs: recycleLeaseFake{}, Objects: objects, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), time.Now().UTC()); err == nil {
		t.Fatal("RunOnce() error = nil")
	}
	if repo.permanentCalls != 0 {
		t.Fatal("metadata permanently deleted after object failure")
	}
}

func TestRecycleWorkerTreatsNotFoundAsIdempotent(t *testing.T) {
	media := &biz.Media{ID: 3, OriginalKey: "missing"}
	repo := &recycleMediaRepoFake{owners: []int32{7}, items: []*biz.Media{media}}
	objects := &recycleStorageFake{notFoundKey: "missing"}
	// The worker recognizes the stable NotFound text used by the storage port.
	w := NewRecycleWorker(RecycleWorkerOptions{Medias: repo, Jobs: recycleLeaseFake{}, Objects: objects, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), time.Now().UTC()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if repo.permanentCalls != 1 {
		t.Fatalf("permanent delete calls = %d, want 1", repo.permanentCalls)
	}
}

func TestRecycleWorkerWaitsForActiveMediaLeaseBeforeDeletingObjects(t *testing.T) {
	media := &biz.Media{ID: 3, OriginalKey: "original"}
	repo := &recycleMediaRepoFake{owners: []int32{7}, items: []*biz.Media{media}}
	objects := &recycleStorageFake{}
	w := NewRecycleWorker(RecycleWorkerOptions{Medias: repo, Jobs: recycleLeaseFake{active: true}, Objects: objects, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), time.Now().UTC()); err == nil {
		t.Fatal("RunOnce() error = nil while a media lease is active")
	}
	if len(objects.deleted) != 0 || repo.permanentCalls != 0 {
		t.Fatalf("deleted objects=%v permanent calls=%d while lease is active", objects.deleted, repo.permanentCalls)
	}
}

func TestRecycleWorkerFailureDoesNotBlockNextPageAndWrapsForRetry(t *testing.T) {
	repo := &recycleMediaRepoFake{owners: []int32{7}, items: []*biz.Media{
		{ID: 1, OwnerID: 7, OriginalKey: "bad"},
		{ID: 2, OwnerID: 8, OriginalKey: "good"},
	}}
	objects := &recycleStorageFake{failKey: "bad"}
	w := NewRecycleWorker(RecycleWorkerOptions{Medias: repo, Jobs: recycleLeaseFake{}, Objects: objects, Batch: 1, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), time.Now()); err == nil {
		t.Fatal("expected first media failure")
	}
	if err := w.RunOnce(context.Background(), time.Now()); err != nil {
		t.Fatalf("later owner blocked: %v", err)
	}
	if repo.permanentCalls != 1 {
		t.Fatalf("later owner's media was not deleted: %d", repo.permanentCalls)
	}
	if err := w.RunOnce(context.Background(), time.Now()); err == nil {
		t.Fatal("expected failed media to be retried after wrap")
	}
}

func TestRecycleWorkerEventFailureDoesNotBlockNextPage(t *testing.T) {
	events := &recycleEventRepoFake{items: []*biz.Event{{ID: 1, OwnerID: 7}, {ID: 2, OwnerID: 8}}, failID: 1}
	w := NewRecycleWorker(RecycleWorkerOptions{Medias: &recycleMediaRepoFake{}, Events: events, Jobs: recycleLeaseFake{}, Objects: &recycleStorageFake{}, Batch: 1, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), time.Now()); err == nil {
		t.Fatal("expected first event failure")
	}
	if err := w.RunOnce(context.Background(), time.Now()); err != nil {
		t.Fatalf("later event blocked: %v", err)
	}
	if len(events.deletedIDs) != 1 || events.deletedIDs[0] != 2 {
		t.Fatalf("later event not purged: %v", events.deletedIDs)
	}
}

func TestRecycleWorkerScansBoundedMultipleMediaPagesPerRun(t *testing.T) {
	repo := &recycleMediaRepoFake{items: []*biz.Media{
		{ID: 1, OwnerID: 7, OriginalKey: "bad"},
		{ID: 2, OwnerID: 7, OriginalKey: "good-2"},
		{ID: 3, OwnerID: 8, OriginalKey: "good-3"},
		{ID: 4, OwnerID: 8, OriginalKey: "good-4"},
		{ID: 5, OwnerID: 9, OriginalKey: "good-5"},
	}}
	w := NewRecycleWorker(RecycleWorkerOptions{Medias: repo, Jobs: recycleLeaseFake{}, Objects: &recycleStorageFake{failKey: "bad"}, Batch: 2, Logger: log.NewStdLogger(io.Discard)})
	if err := w.RunOnce(context.Background(), time.Now()); err == nil {
		t.Fatal("expected first media failure")
	}
	if repo.permanentCalls != 3 {
		t.Fatalf("first run should process two pages and skip the failed row, deleted=%d", repo.permanentCalls)
	}
	if err := w.RunOnce(context.Background(), time.Now()); err != nil {
		t.Fatalf("next run failed: %v", err)
	}
	if repo.permanentCalls != 4 {
		t.Fatalf("next run did not advance to remaining row, deleted=%d", repo.permanentCalls)
	}
}
