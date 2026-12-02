package biz

import (
	"context"
	"errors"
	"github.com/go-kratos/kratos/v2/log"
	"io"
	"lifevault-service/internal/auth"
	"reflect"
	"testing"
)

type coverFake struct {
	calls int
	owner int32
	ids   []int32
	fail  bool
}

func (f *coverFake) ByPlans(_ context.Context, owner int32, ids []int32) (map[int32][]*EventCover, error) {
	f.calls++
	f.owner = owner
	f.ids = ids
	if f.fail {
		return nil, errors.New("query failed")
	}
	return map[int32][]*EventCover{1: {{EventID: 3, LatestMediaID: 4, DisplayMediaID: 4, DisplayUsage: "thumbnail"}}}, nil
}
func (f *coverFake) ByEvents(_ context.Context, owner int32, ids []int32) (map[int32]*EventCover, error) {
	f.calls++
	f.owner = owner
	f.ids = ids
	if f.fail {
		return nil, errors.New("query failed")
	}
	return map[int32]*EventCover{3: {EventID: 3, LatestMediaID: 4, DisplayMediaID: 4, DisplayUsage: "thumbnail"}}, nil
}
func TestPlanCoversBatchAndDetail(t *testing.T) {
	f := &coverFake{}
	repo := planRepoBizFake{listFn: func(context.Context, int32) ([]*Plan, error) { return []*Plan{{ID: 1}, {ID: 2}}, nil }, getFn: func(context.Context, int32, int32) (*Plan, error) { return &Plan{ID: 1}, nil }}
	uc := NewPlanUsecaseWithCovers(repo, f, log.NewStdLogger(io.Discard))
	ctx := auth.WithAccountID(context.Background(), 7)
	list, err := uc.ListPlans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 || f.owner != 7 || !reflect.DeepEqual(f.ids, []int32{1, 2}) || len(list.Items[0].Covers) != 1 || len(list.Items[1].Covers) != 0 {
		t.Fatal("missing batch or owner-scoped covers")
	}
	detail, err := uc.GetPlan(ctx, 1)
	if err != nil || detail.Plan.Covers[0].LatestMediaId != 4 {
		t.Fatal("detail cover missing")
	}
	f.fail = true
	if _, err := uc.GetPlan(ctx, 1); err == nil {
		t.Fatal("cover failure hidden")
	}
}
func TestEventCoversBatchAndDetail(t *testing.T) {
	f := &coverFake{}
	events := eventRepoBizFake{listFn: func(context.Context, int32, int32) ([]*Event, error) { return []*Event{{ID: 3}, {ID: 5}}, nil }, getFn: func(context.Context, int32, int32) (*Event, error) { return &Event{ID: 3}, nil }}
	plans := planRepoBizFake{getFn: func(context.Context, int32, int32) (*Plan, error) { return &Plan{ID: 1}, nil }}
	uc := NewEventUsecaseWithCovers(events, plans, nil, nil, nil, f, log.NewStdLogger(io.Discard))
	ctx := auth.WithAccountID(context.Background(), 7)
	list, err := uc.ListEvents(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 || f.owner != 7 || !reflect.DeepEqual(f.ids, []int32{3, 5}) || list.Items[0].Cover == nil || list.Items[1].Cover != nil {
		t.Fatal("missing batch or owner-scoped covers")
	}
	detail, err := uc.GetEvent(ctx, 3)
	if err != nil || detail.Event.Cover == nil || detail.Event.Cover.LatestMediaId != 4 {
		t.Fatal("detail cover missing")
	}
	f.fail = true
	if _, err := uc.ListEvents(ctx, 1); err == nil {
		t.Fatal("cover failure hidden")
	}
}
