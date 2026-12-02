package data

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestCoverMosaicCountsAndLatestOrder(t *testing.T) {
	repos := newMediaTestRepos(t)
	ctx := context.Background()
	cover := NewCoverRepo(repos.data)
	plan := createEventTestPlan(t, repos.planRepo, 7, "covers")
	wantCounts := []int{0, 1, 2, 2, 4, 4}
	for count := 0; count <= 5; count++ {
		var latest int32
		if count > 0 {
			event := createEventRecord(t, repos.eventRepo, 7, plan.ID, fmt.Sprint(count), "")
			latest = event.ID
			createMediaRecord(t, repos.mediaRepo, 7, event.ID, fmt.Sprint(count), nil, nil)
		}
		got, err := cover.ByPlans(ctx, 7, []int32{plan.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(got[plan.ID]) != wantCounts[count] {
			t.Fatalf("count %d: got %d", count, len(got[plan.ID]))
		}
		if count > 0 && got[plan.ID][0].EventID != latest {
			t.Fatal("latest event not first")
		}
	}
}

func TestCoverFallbackOwnerDeleteRestoreAndMove(t *testing.T) {
	repos := newMediaTestRepos(t)
	ctx := context.Background()
	repo := NewCoverRepo(repos.data)
	event := createMediaTestEvent(t, repos, 7, "event")
	old := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "old", nil, nil)
	latest := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "latest", nil, nil)
	// Same timestamp: IDs break ties; restoring the old media must not make it latest.
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := repos.data.db.Model(&Media{}).Where("event_id = ?", event.ID).Update("created_at", at).Error; err != nil {
		t.Fatal(err)
	}
	if err := repos.data.db.Model(&Media{}).Where("id = ?", old.ID).Updates(map[string]interface{}{"processing_status": "ready", "thumbnail_key": "test/thumbnail"}).Error; err != nil {
		t.Fatal(err)
	}
	check := func(display int32) {
		t.Helper()
		got, err := repo.ByEvents(ctx, 7, []int32{event.ID})
		if err != nil {
			t.Fatal(err)
		}
		c := got[event.ID]
		if c == nil || c.LatestMediaID != latest.ID || c.DisplayMediaID != display {
			t.Fatalf("wrong cover: %+v", c)
		}
	}
	check(old.ID)
	if err := repos.data.db.Model(&Media{}).Where("id = ?", latest.ID).Update("processing_status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	check(old.ID)
	if err := repos.data.db.Model(&Media{}).Where("id = ?", old.ID).Update("deleted_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	check(0)
	if err := repos.data.db.Model(&Media{}).Where("id = ?", old.ID).Update("deleted_at", nil).Error; err != nil {
		t.Fatal(err)
	}
	check(old.ID)
	if err := repos.data.db.Model(&Media{}).Where("id = ?", latest.ID).Updates(map[string]interface{}{"media_type": "video", "processing_status": "ready", "cover_key": "test/cover"}).Error; err != nil {
		t.Fatal(err)
	}
	check(latest.ID)
	got, _ := repo.ByEvents(ctx, 7, []int32{event.ID})
	if got[event.ID].DisplayUsage != "cover" {
		t.Fatal("video must use cover")
	}
	if err := repos.data.db.Model(&Media{}).Where("id = ?", latest.ID).Update("deleted_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	afterDelete, err := repo.ByEvents(ctx, 7, []int32{event.ID})
	if err != nil || afterDelete[event.ID] == nil || afterDelete[event.ID].LatestMediaID != old.ID || afterDelete[event.ID].DisplayMediaID != old.ID {
		t.Fatal("deleting latest did not reveal prior cover")
	}
	if err := repos.data.db.Model(&Media{}).Where("id = ?", latest.ID).Update("deleted_at", nil).Error; err != nil {
		t.Fatal(err)
	}
	other, err := repo.ByEvents(ctx, 8, []int32{event.ID})
	if err != nil || len(other) != 0 {
		t.Fatalf("owner leak: %v %v", other, err)
	}
	otherPlan, err := repo.ByPlans(ctx, 8, []int32{event.PlanID})
	if err != nil || len(otherPlan) != 0 {
		t.Fatalf("plan owner leak: %v %v", otherPlan, err)
	}
	target := createEventTestPlan(t, repos.planRepo, 7, "target")
	if _, err := repos.eventRepo.Move(ctx, 7, event.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	plans, err := repo.ByPlans(ctx, 7, []int32{event.PlanID, target.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans[event.PlanID]) != 0 || len(plans[target.ID]) != 1 {
		t.Fatal("move not reflected")
	}
	if err := repos.eventRepo.SoftDelete(ctx, 7, event.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	deleted, err := repo.ByEvents(ctx, 7, []int32{event.ID})
	if err != nil || len(deleted) != 0 {
		t.Fatal("deleted event exposed")
	}
	plans, err = repo.ByPlans(ctx, 7, []int32{target.ID})
	if err != nil || len(plans[target.ID]) != 0 {
		t.Fatal("deleted event exposed in plan")
	}
}

func TestCoverIgnoresEmptyUnconfirmedAndForeignMedia(t *testing.T) {
	repos := newMediaTestRepos(t)
	ctx := context.Background()
	repo := NewCoverRepo(repos.data)
	event := createMediaTestEvent(t, repos, 7, "empty")
	covers, err := repo.ByPlans(ctx, 7, []int32{event.PlanID})
	if err != nil || len(covers[event.PlanID]) != 0 {
		t.Fatal("empty event contributes cover")
	}
	foreign := createMediaRecord(t, repos.mediaRepo, 8, event.ID, "foreign", nil, nil)
	unconfirmed := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "unconfirmed", nil, nil)
	if err := repos.data.db.Model(&Media{}).Where("id = ?", unconfirmed.ID).Update("upload_status", "pending").Error; err != nil {
		t.Fatal(err)
	}
	result, err := repo.ByEvents(ctx, 7, []int32{event.ID})
	if err != nil || len(result) != 0 {
		t.Fatalf("foreign/unconfirmed media leaked (%d): %+v %v", foreign.ID, result, err)
	}
	ready := createMediaRecord(t, repos.mediaRepo, 7, event.ID, "missing-thumbnail", nil, nil)
	if err := repos.data.db.Model(&Media{}).Where("id = ?", ready.ID).Update("processing_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	result, err = repo.ByEvents(ctx, 7, []int32{event.ID})
	if err != nil || result[event.ID] == nil || result[event.ID].DisplayMediaID != 0 {
		t.Fatal("missing derived asset must be placeholder")
	}
	for _, byPlan := range []bool{false, true} {
		id := event.ID
		if byPlan {
			id = event.PlanID
		}
		var explain []struct {
			Table string
			Type  string
			Key   *string
			Rows  int64
			Extra string
		}
		if err := repos.data.db.Raw("EXPLAIN "+coverQuery(byPlan), 7, 7, 7, []int32{id}).Scan(&explain).Error; err != nil {
			t.Fatal(err)
		}
		for _, row := range explain {
			key := "none"
			if row.Key != nil {
				key = *row.Key
			}
			t.Logf("byPlan=%v table=%s access=%s key=%s estimatedRows=%d extra=%s", byPlan, row.Table, row.Type, key, row.Rows, row.Extra)
		}
	}
}
