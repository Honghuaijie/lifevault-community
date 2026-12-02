package biz

import (
	"context"
	"errors"
	"github.com/go-kratos/kratos/v2/log"
	"io"
	"lifevault-service/internal/auth"
	"reflect"
	"testing"
	"time"
)

type coverEventRepo struct {
	EventRepo
	calls  *[]string
	event  *Event
	setErr error
}

func (r coverEventRepo) GetByIDForUpdate(context.Context, int32, int32) (*Event, error) {
	*r.calls = append(*r.calls, "event lock")
	return r.event, nil
}
func (r coverEventRepo) GetDeletedByIDForUpdate(context.Context, int32, int32) (*Event, error) {
	panic("not called")
}
func (r coverEventRepo) SetCover(_ context.Context, owner, id, mediaID int32) (*Event, error) {
	*r.calls = append(*r.calls, "cover write")
	if owner != 7 || id != 3 {
		panic("unscoped write")
	}
	if r.setErr != nil {
		return nil, r.setErr
	}
	copy := *r.event
	copy.CoverMediaID = mediaID
	return &copy, nil
}

type coverMediaRepo struct {
	MediaRepo
	calls *[]string
	media *Media
}

func (r coverMediaRepo) GetByIDForUpdate(_ context.Context, owner, id int32) (*Media, error) {
	*r.calls = append(*r.calls, "media lock")
	if owner != 7 || id != 4 {
		panic("unscoped media read")
	}
	return r.media, nil
}

func TestSetEventCoverLocksEventBeforeMediaAndReturnsCovers(t *testing.T) {
	calls := []string{}
	covers := &coverFake{}
	events := coverEventRepo{calls: &calls, event: &Event{ID: 3, OwnerID: 7, PlanID: 1, Name: "name", NoteJSON: `{"type":"doc"}`}}
	media := coverMediaRepo{calls: &calls, media: &Media{ID: 4, OwnerID: 7, EventID: 3, UploadStatus: MediaUploadStatusConfirmed, ProcessingStatus: MediaProcessingStatusReady, MediaType: "video", CoverKey: "cover"}}
	plans := eventPlanRepoBizFake{touchFn: func(_ context.Context, owner, id int32, _ time.Time) error {
		calls = append(calls, "plan touch")
		if owner != 7 || id != 1 {
			t.Fatal("unscoped plan touch")
		}
		return nil
	}}
	uc := NewEventUsecaseWithCovers(events, plans, mediaTxFake{}, media, nil, covers, log.NewStdLogger(io.Discard))
	got, err := uc.SetEventCover(auth.WithAccountID(context.Background(), 7), 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"event lock", "media lock", "cover write", "plan touch"}) {
		t.Fatalf("unsafe lock order: %v", calls)
	}
	if got.Event.CoverMediaId != 4 || got.Event.Cover == nil || got.Event.NoteJson != events.event.NoteJSON || covers.calls != 1 {
		t.Fatalf("incomplete reply %+v", got)
	}
	calls = nil
	events.setErr = errors.New("write failed")
	uc.events = events
	if _, err := uc.SetEventCover(auth.WithAccountID(context.Background(), 7), 3, 0); err == nil {
		t.Fatal("write error hidden")
	}
	if !reflect.DeepEqual(calls, []string{"event lock", "cover write"}) {
		t.Fatalf("reset read media or touched plan after failure: %v", calls)
	}
}
