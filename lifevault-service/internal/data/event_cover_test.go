package data

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/service"

	"github.com/go-kratos/kratos/v2/log"
)

func TestSetEventCoverLifecycleAndMetadata(t *testing.T) {
	repos := newMediaTestRepos(t)
	ctx := auth.WithAccountID(context.Background(), 7)
	event := createMediaTestEvent(t, repos, 7, "manual")
	old := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "old", nil, nil)
	latest := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "latest", nil, nil)
	for _, id := range []int32{old.ID, latest.ID} {
		if err := repos.data.db.Model(&Media{}).Where("id = ?", id).Updates(map[string]any{"processing_status": "ready", "thumbnail_key": "test/thumb"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := service.NewEventService(biz.NewEventUsecaseWithCovers(repos.eventRepo, repos.planRepo, repos.data, repos.mediaRepo, nil, NewCoverRepo(repos.data), log.NewStdLogger(io.Discard)))
	set := func(id int32) *v1.EventInfo {
		t.Helper()
		reply, err := svc.SetEventCover(ctx, &v1.SetEventCoverRequest{Id: event.ID, MediaId: id})
		if err != nil {
			t.Fatal(err)
		}
		if reply.Code != 0 || reply.Message != "SetEventCover success" || reply.Data == nil || reply.Data.Event == nil {
			t.Fatalf("bad envelope: %+v", reply)
		}
		info := reply.Data.Event
		if info.Id != event.ID || info.PlanId != event.PlanID || info.Name != event.Name || info.EventDate == "" || info.CoverMediaId != id || info.Cover == nil {
			t.Fatalf("incomplete event: %+v", info)
		}
		return info
	}
	set(old.ID) // Repeating the same choice is idempotent.
	if info := set(old.ID); info.Cover.DisplayMediaId != old.ID || info.Cover.LatestMediaId != latest.ID {
		t.Fatalf("manual choice lost: %+v", info)
	}
	// A metadata writer carrying an old snapshot must never overwrite the choice.
	event.Name = "renamed"
	if _, err := repos.eventRepo.Update(ctx, 7, event); err != nil {
		t.Fatal(err)
	}
	newer := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "newer", nil, nil)
	if err := repos.data.db.Model(&Media{}).Where("id = ?", newer.ID).Updates(map[string]any{"processing_status": "ready", "thumbnail_key": "test/newer"}).Error; err != nil {
		t.Fatal(err)
	}
	check := func(display int32) {
		t.Helper()
		got, err := NewCoverRepo(repos.data).ByEvents(ctx, 7, []int32{event.ID})
		if err != nil {
			t.Fatal(err)
		}
		if c := got[event.ID]; c == nil || c.DisplayMediaID != display || c.LatestMediaID != newer.ID {
			t.Fatalf("wrong cover: %+v", c)
		}
		plans, err := NewCoverRepo(repos.data).ByPlans(ctx, 7, []int32{event.PlanID})
		if err != nil {
			t.Fatal(err)
		}
		if len(plans[event.PlanID]) != 1 || plans[event.PlanID][0].DisplayMediaID != display {
			t.Fatalf("plan preference missing: %+v", plans)
		}
	}
	check(old.ID)
	deletedAt := time.Now().UTC()
	if _, err := repos.mediaRepo.SoftDelete(ctx, 7, old.ID, deletedAt, deletedAt.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	check(newer.ID)
	if _, err := repos.mediaRepo.Restore(ctx, 7, old.ID); err != nil {
		t.Fatal(err)
	}
	check(old.ID)
	for _, patch := range []map[string]any{{"processing_status": "failed"}, {"processing_status": "ready", "thumbnail_key": ""}, {"thumbnail_key": "test/thumb", "upload_status": "pending"}} {
		if err := repos.data.db.Model(&Media{}).Where("id = ?", old.ID).Updates(patch).Error; err != nil {
			t.Fatal(err)
		}
		check(newer.ID)
	}
	if err := repos.data.db.Model(&Media{}).Where("id = ?", old.ID).Update("upload_status", "confirmed").Error; err != nil {
		t.Fatal(err)
	}
	check(old.ID)
	// Retaining an unavailable/foreign preference must not expose it through aggregation.
	other := createMediaTestEvent(t, repos, 7, "other")
	otherMedia := createMediaRecord(t, repos.mediaRepo, 7, other.ID, "other", nil, nil)
	foreign := createMediaRecord(t, repos.mediaRepo, 8, event.ID, "foreign", nil, nil)
	for _, id := range []int32{otherMedia.ID, foreign.ID} {
		if err := repos.data.db.Model(&Media{}).Where("id = ?", id).Updates(map[string]any{"processing_status": "ready", "thumbnail_key": "foreign/thumb"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int32{otherMedia.ID, foreign.ID, 2147483647} {
		if err := repos.data.db.Model(&Event{}).Where("id = ?", event.ID).Update("cover_media_id", id).Error; err != nil {
			t.Fatal(err)
		}
		check(newer.ID)
	}
	// Renaming preserved metadata while changing only cover; reset returns current metadata.
	event.Name = "renamed"
	info := set(0)
	if info.Name != "renamed" || info.Cover.DisplayMediaId != newer.ID {
		t.Fatalf("reset wrong: %+v", info)
	}
	target := createEventTestPlan(t, repos.planRepo, 7, "target")
	set(old.ID)
	if _, err := repos.eventRepo.Move(ctx, 7, event.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	moved, err := repos.eventRepo.GetByID(ctx, 7, event.ID)
	if err != nil || moved == nil || moved.CoverMediaID != old.ID {
		t.Fatalf("move lost preference: %+v %v", moved, err)
	}
}

func TestSetEventCoverRejectsInvalidAndForeignMedia(t *testing.T) {
	repos := newMediaTestRepos(t)
	ctx := auth.WithAccountID(context.Background(), 7)
	event := createMediaTestEvent(t, repos, 7, "guard")
	other := createMediaTestEvent(t, repos, 7, "other")
	foreignEvent := createMediaTestEvent(t, repos, 8, "foreign")
	media := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "valid", nil, nil)
	otherMedia := createMediaRecord(t, repos.mediaRepo, 7, other.ID, "other", nil, nil)
	foreignMedia := createMediaRecord(t, repos.mediaRepo, 8, event.ID, "foreign", nil, nil)
	svc := service.NewEventService(biz.NewEventUsecaseWithCovers(repos.eventRepo, repos.planRepo, repos.data, repos.mediaRepo, nil, NewCoverRepo(repos.data), log.NewStdLogger(io.Discard)))
	if _, err := svc.SetEventCover(ctx, nil); err == nil {
		t.Fatal("nil request accepted")
	}
	cases := []struct {
		name             string
		eventID, mediaID int32
		patch            map[string]any
	}{
		{"negative media", event.ID, -1, nil}, {"invalid event", 0, 0, nil}, {"missing event", 2147483647, 0, nil}, {"foreign event", foreignEvent.ID, 0, nil},
		{"other event media", event.ID, otherMedia.ID, nil}, {"foreign media", event.ID, foreignMedia.ID, nil}, {"missing media", event.ID, 2147483647, nil},
		{"not ready", event.ID, media.ID, map[string]any{"processing_status": "processing"}},
		{"missing derivative", event.ID, media.ID, map[string]any{"processing_status": "ready", "thumbnail_key": ""}},
		{"unconfirmed", event.ID, media.ID, map[string]any{"processing_status": "ready", "thumbnail_key": "test/thumb", "upload_status": "pending"}},
		{"unsupported media", event.ID, media.ID, map[string]any{"upload_status": "confirmed", "media_type": "audio"}},
		{"missing video cover", event.ID, media.ID, map[string]any{"media_type": "video", "cover_key": ""}},
		{"purging media", event.ID, media.ID, map[string]any{"media_type": "image", "purging_at": time.Now()}},
		{"deleted media", event.ID, media.ID, map[string]any{"upload_status": "confirmed", "deleted_at": time.Now()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.patch != nil {
				if err := repos.data.db.Model(&Media{}).Where("id = ?", media.ID).Updates(tc.patch).Error; err != nil {
					t.Fatal(err)
				}
			}
			if _, err := svc.SetEventCover(ctx, &v1.SetEventCoverRequest{Id: tc.eventID, MediaId: tc.mediaID}); err == nil {
				t.Fatal("invalid cover accepted")
			}
		})
	}
	if _, err := svc.SetEventCover(context.Background(), &v1.SetEventCoverRequest{Id: event.ID}); err == nil {
		t.Fatal("unauthenticated reset accepted")
	}
	if err := repos.eventRepo.SoftDelete(ctx, 7, event.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetEventCover(ctx, &v1.SetEventCoverRequest{Id: event.ID}); err == nil {
		t.Fatal("deleted event reset accepted")
	}
}

func TestManualCoverDoesNotChangeMosaicOrderOrCount(t *testing.T) {
	repos := newMediaTestRepos(t)
	ctx := context.Background()
	plan := createEventTestPlan(t, repos.planRepo, 7, "mosaic")
	repo := NewCoverRepo(repos.data)
	for count := 1; count <= 5; count++ {
		event := createEventRecord(t, repos.eventRepo, 7, plan.ID, "event", "")
		preferred := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "preferred", nil, nil)
		latest := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "latest", nil, nil)
		if err := repos.data.db.Model(&Media{}).Where("id = ?", preferred.ID).Updates(map[string]any{"processing_status": "ready", "thumbnail_key": "test/thumb"}).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := repos.eventRepo.SetCover(ctx, 7, event.ID, preferred.ID); err != nil {
			t.Fatal(err)
		}
		got, err := repo.ByPlans(ctx, 7, []int32{plan.ID})
		if err != nil {
			t.Fatal(err)
		}
		want := []int{0, 1, 2, 2, 4, 4}[count]
		if len(got[plan.ID]) != want {
			t.Fatalf("manual choice changed count %d: %+v", count, got)
		}
		first := got[plan.ID][0]
		if first.EventID != event.ID || first.LatestMediaID != latest.ID || first.DisplayMediaID != preferred.ID {
			t.Fatalf("manual choice changed latest ordering: %+v", first)
		}
	}
}

type failingEventCoverRepo struct {
	biz.CoverRepo
	err error
}

func (r failingEventCoverRepo) ByEvents(context.Context, int32, []int32) (map[int32]*biz.EventCover, error) {
	return nil, r.err
}

func TestSetEventCoverRollsBackWhenReplyAggregationFails(t *testing.T) {
	repos := newMediaTestRepos(t)
	ctx := auth.WithAccountID(context.Background(), 7)
	event := createMediaTestEvent(t, repos, 7, "rollback")
	media := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "manual", nil, nil)
	if _, err := repos.eventRepo.SetCover(ctx, 7, event.ID, media.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repos.eventRepo.SetCover(ctx, 8, event.ID, 0); err == nil {
		t.Fatal("repository allowed cross-owner update")
	}
	queryError := errors.New("cover aggregation failed")
	uc := biz.NewEventUsecaseWithCovers(repos.eventRepo, repos.planRepo, repos.data, repos.mediaRepo, nil, failingEventCoverRepo{err: queryError}, log.NewStdLogger(io.Discard))
	if _, err := uc.SetEventCover(ctx, event.ID, 0); !errors.Is(err, queryError) {
		t.Fatalf("aggregation error hidden: %v", err)
	}
	got, err := repos.eventRepo.GetByID(ctx, 7, event.ID)
	if err != nil || got == nil || got.CoverMediaID != media.ID || got.Name != event.Name {
		t.Fatalf("failed response committed preference or metadata change: %+v %v", got, err)
	}
}
