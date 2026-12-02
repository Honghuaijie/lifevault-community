package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	"lifevault-service/internal/data"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type eventRepoServiceFake struct {
	createFn          func(context.Context, int32, *biz.Event) (*biz.Event, error)
	getFn             func(context.Context, int32, int32) (*biz.Event, error)
	getDeletedFn      func(context.Context, int32, int32) (*biz.Event, error)
	listFn            func(context.Context, int32, int32) ([]*biz.Event, error)
	listDeletedFn     func(context.Context, int32) ([]*biz.Event, error)
	updateFn          func(context.Context, int32, *biz.Event) (*biz.Event, error)
	moveFn            func(context.Context, int32, int32, int32) (*biz.Event, error)
	softDeleteFn      func(context.Context, int32, int32, time.Time) error
	restoreFn         func(context.Context, int32, int32) (*biz.Event, error)
	permanentDeleteFn func(context.Context, int32, int32) error
}

func (eventRepoServiceFake) CountDeleted(context.Context, int32) (int64, error) { return 0, nil }

func (r eventRepoServiceFake) Create(ctx context.Context, ownerID int32, event *biz.Event) (*biz.Event, error) {
	if r.createFn != nil {
		return r.createFn(ctx, ownerID, event)
	}
	return nil, nil
}

func (r eventRepoServiceFake) GetByID(ctx context.Context, ownerID int32, id int32) (*biz.Event, error) {
	if r.getFn != nil {
		return r.getFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r eventRepoServiceFake) GetDeletedByID(ctx context.Context, ownerID int32, id int32) (*biz.Event, error) {
	if r.getDeletedFn != nil {
		return r.getDeletedFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r eventRepoServiceFake) ListByPlan(ctx context.Context, ownerID int32, planID int32) ([]*biz.Event, error) {
	if r.listFn != nil {
		return r.listFn(ctx, ownerID, planID)
	}
	return nil, nil
}

func (r eventRepoServiceFake) ListDeleted(ctx context.Context, ownerID int32) ([]*biz.Event, error) {
	if r.listDeletedFn != nil {
		return r.listDeletedFn(ctx, ownerID)
	}
	return nil, nil
}

func (r eventRepoServiceFake) Update(ctx context.Context, ownerID int32, event *biz.Event) (*biz.Event, error) {
	if r.updateFn != nil {
		return r.updateFn(ctx, ownerID, event)
	}
	return nil, nil
}

func (r eventRepoServiceFake) Move(ctx context.Context, ownerID int32, id int32, targetPlanID int32) (*biz.Event, error) {
	if r.moveFn != nil {
		return r.moveFn(ctx, ownerID, id, targetPlanID)
	}
	return nil, nil
}

func (r eventRepoServiceFake) SoftDelete(ctx context.Context, ownerID int32, id int32, deletedAt time.Time) error {
	if r.softDeleteFn != nil {
		return r.softDeleteFn(ctx, ownerID, id, deletedAt)
	}
	return nil
}

func (r eventRepoServiceFake) Restore(ctx context.Context, ownerID int32, id int32) (*biz.Event, error) {
	if r.restoreFn != nil {
		return r.restoreFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r eventRepoServiceFake) PermanentlyDelete(ctx context.Context, ownerID int32, id int32) error {
	if r.permanentDeleteFn != nil {
		return r.permanentDeleteFn(ctx, ownerID, id)
	}
	return nil
}

type eventPlanRepoServiceFake struct {
	createFn func(context.Context, int32, *biz.Plan) (*biz.Plan, error)
	getFn    func(context.Context, int32, int32) (*biz.Plan, error)
	listFn   func(context.Context, int32) ([]*biz.Plan, error)
	updateFn func(context.Context, int32, *biz.Plan) (*biz.Plan, error)
	touchFn  func(context.Context, int32, int32, time.Time) error
	deleteFn func(context.Context, int32, int32) error
	countFn  func(context.Context, int32, int32, bool) (int64, error)
}

func (eventPlanRepoServiceFake) Count(context.Context, int32) (int64, error) { return 0, nil }

func (r eventPlanRepoServiceFake) Create(ctx context.Context, ownerID int32, plan *biz.Plan) (*biz.Plan, error) {
	if r.createFn != nil {
		return r.createFn(ctx, ownerID, plan)
	}
	return nil, nil
}

func (r eventPlanRepoServiceFake) GetByID(ctx context.Context, ownerID int32, id int32) (*biz.Plan, error) {
	if r.getFn != nil {
		return r.getFn(ctx, ownerID, id)
	}
	return nil, nil
}

func (r eventPlanRepoServiceFake) List(ctx context.Context, ownerID int32) ([]*biz.Plan, error) {
	if r.listFn != nil {
		return r.listFn(ctx, ownerID)
	}
	return nil, nil
}

func (r eventPlanRepoServiceFake) Update(ctx context.Context, ownerID int32, plan *biz.Plan) (*biz.Plan, error) {
	if r.updateFn != nil {
		return r.updateFn(ctx, ownerID, plan)
	}
	return nil, nil
}

func (r eventPlanRepoServiceFake) Touch(ctx context.Context, ownerID int32, id int32, touchedAt time.Time) error {
	if r.touchFn != nil {
		return r.touchFn(ctx, ownerID, id, touchedAt)
	}
	return nil
}

func (r eventPlanRepoServiceFake) Delete(ctx context.Context, ownerID int32, id int32) error {
	if r.deleteFn != nil {
		return r.deleteFn(ctx, ownerID, id)
	}
	return nil
}

func (r eventPlanRepoServiceFake) CountEvents(ctx context.Context, ownerID int32, id int32, includeDeleted bool) (int64, error) {
	if r.countFn != nil {
		return r.countFn(ctx, ownerID, id, includeDeleted)
	}
	return 0, nil
}

type eventServiceTxFake struct{}

func (eventServiceTxFake) ExecTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func newTestEventService(events eventRepoServiceFake, plans eventPlanRepoServiceFake) *EventService {
	logger := log.NewStdLogger(io.Discard)
	uc := biz.NewEventUsecase(events, plans, eventServiceTxFake{}, logger)
	return NewEventService(uc)
}

func TestEventServiceCreateEventRejectsInvalidEventDate(t *testing.T) {
	svc := newTestEventService(eventRepoServiceFake{}, eventPlanRepoServiceFake{})

	reply, err := svc.CreateEvent(auth.WithAccountID(context.Background(), 7), &v1.CreateEventRequest{
		PlanId:    3,
		Name:      "Huangshan",
		EventDate: "2026/09/01",
	})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidParam.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventServiceCreateEventRejectsEventDateWithOuterWhitespace(t *testing.T) {
	svc := newTestEventService(eventRepoServiceFake{
		createFn: func(context.Context, int32, *biz.Event) (*biz.Event, error) {
			t.Fatal("expected validation to reject event_date before reaching repo")
			return nil, nil
		},
	}, eventPlanRepoServiceFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*biz.Plan, error) {
			return &biz.Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
		touchFn: func(context.Context, int32, int32, time.Time) error {
			return nil
		},
	})

	reply, err := svc.CreateEvent(auth.WithAccountID(context.Background(), 7), &v1.CreateEventRequest{
		PlanId:    3,
		Name:      "Huangshan",
		EventDate: " 2026-09-01 ",
	})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidParam.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventServiceCreateEventRejectsInvalidNoteJSON(t *testing.T) {
	svc := newTestEventService(eventRepoServiceFake{}, eventPlanRepoServiceFake{})

	reply, err := svc.CreateEvent(auth.WithAccountID(context.Background(), 7), &v1.CreateEventRequest{
		PlanId:    3,
		Name:      "Huangshan",
		EventDate: "2026-09-01",
		NoteJson:  `{"type":"doc"`,
	})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidParam.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventServiceCreateEventRejectsMalformedNoteJSONShape(t *testing.T) {
	testCases := []struct {
		name     string
		noteJSON string
	}{
		{name: "root type not doc", noteJSON: `{"type":"paragraph","content":[]}`},
		{name: "root content not array", noteJSON: `{"type":"doc","content":{}}`},
		{name: "child missing type", noteJSON: `{"type":"doc","content":[{}]}`},
		{name: "attrs not object", noteJSON: `{"type":"doc","content":[{"type":"paragraph","attrs":[]}]}`},
		{name: "marks not array", noteJSON: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hi","marks":{}}]}]}`},
		{name: "mark missing type", noteJSON: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hi","marks":[{}]}]}]}`},
		{name: "text node content forbidden", noteJSON: `{"type":"doc","content":[{"type":"text","text":"hi","content":[]}]}`},
		{name: "text node text must string", noteJSON: `{"type":"doc","content":[{"type":"text","text":1}]}`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestEventService(eventRepoServiceFake{
				createFn: func(context.Context, int32, *biz.Event) (*biz.Event, error) {
					t.Fatal("expected validation to reject note_json before reaching repo")
					return nil, nil
				},
			}, eventPlanRepoServiceFake{
				getFn: func(_ context.Context, ownerID int32, id int32) (*biz.Plan, error) {
					return &biz.Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
				},
				touchFn: func(context.Context, int32, int32, time.Time) error {
					return nil
				},
			})

			reply, err := svc.CreateEvent(auth.WithAccountID(context.Background(), 7), &v1.CreateEventRequest{
				PlanId:    3,
				Name:      "Huangshan",
				EventDate: "2026-09-01",
				NoteJson:  tc.noteJSON,
			})

			if reply != nil {
				t.Fatalf("expected nil reply, got %+v", reply)
			}
			if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidParam.Code {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestEventServiceUpdateEventRejectsOversizedNoteJSON(t *testing.T) {
	svc := newTestEventService(eventRepoServiceFake{}, eventPlanRepoServiceFake{})
	oversized := string(make([]byte, 200*1024+1))

	reply, err := svc.UpdateEvent(auth.WithAccountID(context.Background(), 7), &v1.UpdateEventRequest{
		Id:        9,
		Name:      "Huangshan",
		EventDate: "2026-09-01",
		NoteJson:  oversized,
	})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidParam.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventServiceCreateEventRejectsOversizedRawNoteJSONWithWhitespace(t *testing.T) {
	svc := newTestEventService(eventRepoServiceFake{
		createFn: func(context.Context, int32, *biz.Event) (*biz.Event, error) {
			t.Fatal("expected validation to reject oversized raw note_json before reaching repo")
			return nil, nil
		},
	}, eventPlanRepoServiceFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*biz.Plan, error) {
			return &biz.Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
		touchFn: func(context.Context, int32, int32, time.Time) error {
			return nil
		},
	})

	rawOversized := strings.Repeat(" ", maxEventNoteBytes-len(`{"type":"doc","content":[]}`)+2) + `{"type":"doc","content":[]}`
	reply, err := svc.CreateEvent(auth.WithAccountID(context.Background(), 7), &v1.CreateEventRequest{
		PlanId:    3,
		Name:      "Huangshan",
		EventDate: "2026-09-01",
		NoteJson:  rawOversized,
	})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidParam.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventServiceCreateEventAcceptsNoteJSONAtRawByteLimit(t *testing.T) {
	var captured *biz.Event
	svc := newTestEventService(eventRepoServiceFake{
		createFn: func(_ context.Context, _ int32, event *biz.Event) (*biz.Event, error) {
			copied := *event
			captured = &copied
			return &copied, nil
		},
	}, eventPlanRepoServiceFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*biz.Plan, error) {
			return &biz.Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
		touchFn: func(context.Context, int32, int32, time.Time) error {
			return nil
		},
	})

	padding := strings.Repeat(" ", maxEventNoteBytes-len(`{"type":"doc","content":[]}`))
	rawAtLimit := padding + `{"type":"doc","content":[]}`
	reply, err := svc.CreateEvent(auth.WithAccountID(context.Background(), 7), &v1.CreateEventRequest{
		PlanId:    3,
		Name:      "Huangshan",
		EventDate: "2026-09-01",
		NoteJson:  rawAtLimit,
	})

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if reply == nil || reply.Data == nil || reply.Data.Event == nil {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if captured == nil || captured.NoteJSON != `{"type":"doc","content":[]}` {
		t.Fatalf("unexpected captured note json: %+v", captured)
	}
}

func TestEventServiceCreateEventAcceptsValidTipTapNoteJSON(t *testing.T) {
	var captured *biz.Event
	svc := newTestEventService(eventRepoServiceFake{
		createFn: func(_ context.Context, _ int32, event *biz.Event) (*biz.Event, error) {
			copied := *event
			captured = &copied
			return &copied, nil
		},
	}, eventPlanRepoServiceFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*biz.Plan, error) {
			return &biz.Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
		touchFn: func(context.Context, int32, int32, time.Time) error {
			return nil
		},
	})

	valid := `{"type":"doc","content":[{"type":"paragraph","attrs":{"align":"left"},"content":[{"type":"text","text":"hello","marks":[{"type":"bold"}]}]},{"type":"custom_block","attrs":{"foo":"bar"},"content":[]}]}`
	reply, err := svc.CreateEvent(auth.WithAccountID(context.Background(), 7), &v1.CreateEventRequest{
		PlanId:    3,
		Name:      "Huangshan",
		EventDate: "2026-09-01",
		NoteJson:  valid,
	})

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if reply == nil || reply.Data == nil || reply.Data.Event == nil {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if captured == nil || captured.NoteJSON != valid {
		t.Fatalf("unexpected captured note json: %+v", captured)
	}
}

func TestEventServiceMoveEventRejectsInvalidTargetPlanID(t *testing.T) {
	svc := newTestEventService(eventRepoServiceFake{}, eventPlanRepoServiceFake{})

	reply, err := svc.MoveEvent(auth.WithAccountID(context.Background(), 7), &v1.MoveEventRequest{
		Id:           9,
		TargetPlanId: 0,
	})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidID.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventServiceCreateEventPassesParsedValuesToUsecase(t *testing.T) {
	var captured *biz.Event
	now := time.Date(2026, time.September, 1, 10, 0, 0, 0, time.UTC)
	svc := newTestEventService(eventRepoServiceFake{
		createFn: func(_ context.Context, ownerID int32, event *biz.Event) (*biz.Event, error) {
			if ownerID != 7 {
				t.Fatalf("ownerID: got %d want 7", ownerID)
			}
			copied := *event
			captured = &copied
			return &biz.Event{
				ID:        11,
				OwnerID:   ownerID,
				PlanID:    event.PlanID,
				Name:      event.Name,
				EventDate: event.EventDate,
				Location:  event.Location,
				NoteJSON:  event.NoteJSON,
				CreatedAt: now,
				UpdatedAt: now,
			}, nil
		},
	}, eventPlanRepoServiceFake{
		getFn: func(_ context.Context, ownerID int32, id int32) (*biz.Plan, error) {
			return &biz.Plan{ID: id, OwnerID: ownerID, Name: "Trips"}, nil
		},
		touchFn: func(context.Context, int32, int32, time.Time) error {
			return nil
		},
	})

	reply, err := svc.CreateEvent(auth.WithAccountID(context.Background(), 7), &v1.CreateEventRequest{
		PlanId:    3,
		Name:      "  Huangshan  ",
		EventDate: "2026-09-01",
		Location:  "  Anhui  ",
		NoteJson:  `{"type":"doc","content":[]}`,
	})

	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if reply == nil || reply.Data == nil || reply.Data.Event == nil {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if captured == nil {
		t.Fatal("expected captured input")
	}
	if captured.PlanID != 3 || captured.Name != "Huangshan" || captured.Location != "Anhui" {
		t.Fatalf("unexpected captured event: %+v", captured)
	}
	if captured.NoteJSON != `{"type":"doc","content":[]}` {
		t.Fatalf("unexpected note json: %q", captured.NoteJSON)
	}
	if captured.EventDate.Format("2006-01-02") != "2026-09-01" {
		t.Fatalf("unexpected event date: %s", captured.EventDate.Format(time.RFC3339))
	}
	if reply.Code != 0 || reply.Message != successMessage("CreateEvent") {
		t.Fatalf("unexpected reply meta: %+v", reply)
	}
}

func TestEventServiceGetEventPreservesDateOnlySemanticsFromMySQL(t *testing.T) {
	setServiceTestLocalTimezone(t, time.FixedZone("UTC+8", 8*60*60))
	repos := newEventServiceMySQLDeps(t)

	plan, err := repos.planRepo.Create(context.Background(), 7, &biz.Plan{
		Name:        "Trips",
		Description: "mountains",
	})
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	created, err := repos.eventRepo.Create(context.Background(), 7, &biz.Event{
		PlanID:    plan.ID,
		Name:      "Huangshan",
		EventDate: time.Date(2026, 9, 1, 15, 0, 0, 0, time.UTC),
		Location:  "Anhui",
	})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}

	reply, err := repos.service.GetEvent(auth.WithAccountID(context.Background(), 7), &v1.GetEventRequest{Id: created.ID})
	if err != nil {
		t.Fatalf("get event: %v", err)
	}
	if reply == nil || reply.Data == nil || reply.Data.Event == nil {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if reply.Data.Event.EventDate != "2026-09-01" {
		t.Fatalf("expected stable event_date, got %q", reply.Data.Event.EventDate)
	}
}

func TestEventServiceDeleteEventRejectsInvalidID(t *testing.T) {
	svc := newTestEventService(eventRepoServiceFake{}, eventPlanRepoServiceFake{})

	reply, err := svc.DeleteEvent(auth.WithAccountID(context.Background(), 7), &v1.DeleteEventRequest{Id: 0})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidID.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEventServicePermanentlyDeleteEventRejectsInvalidID(t *testing.T) {
	svc := newTestEventService(eventRepoServiceFake{}, eventPlanRepoServiceFake{})

	reply, err := svc.PermanentlyDeleteEvent(auth.WithAccountID(context.Background(), 7), &v1.PermanentlyDeleteEventRequest{Id: 0})

	if reply != nil {
		t.Fatalf("expected nil reply, got %+v", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidID.Code {
		t.Fatalf("unexpected error: %v", err)
	}
}

type eventServiceMySQLDeps struct {
	service   *EventService
	planRepo  biz.PlanRepo
	eventRepo biz.EventRepo
}

func newEventServiceMySQLDeps(t *testing.T) *eventServiceMySQLDeps {
	t.Helper()

	db := openEventServiceTestDB(t)
	logger := log.NewStdLogger(io.Discard)
	dataLayer, cleanup, err := data.NewData(&conf.Data{}, logger, db)
	if err != nil {
		t.Fatalf("new data layer: %v", err)
	}
	t.Cleanup(cleanup)
	resetEventServiceTestTables(t, db)

	planRepo := data.NewPlanRepo(dataLayer, logger)
	eventRepo := data.NewEventRepo(dataLayer, logger)
	uc := biz.NewEventUsecase(eventRepo, planRepo, dataLayer, logger)
	return &eventServiceMySQLDeps{
		service:   NewEventService(uc),
		planRepo:  planRepo,
		eventRepo: eventRepo,
	}
}

func openEventServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	driver := os.Getenv("TEST_DB_DRIVER")
	source := os.Getenv("TEST_DB_SOURCE")
	host := os.Getenv("TEST_DB_HOST")
	port := os.Getenv("TEST_DB_PORT")
	user := os.Getenv("TEST_DB_USER")
	password := os.Getenv("TEST_DB_PASSWORD")
	name := os.Getenv("TEST_DB_NAME")

	dsn := ""
	switch {
	case strings.TrimSpace(source) != "":
		if driver != "" && driver != "mysql" {
			t.Fatalf("unsupported TEST_DB_DRIVER %q, want mysql", driver)
		}
		dsn = source
	case host != "" && port != "" && user != "" && password != "" && name != "":
		dsn = fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local", user, password, host, port, name)
	default:
		t.Skip("skip mysql integration test: TEST_DB_SOURCE or TEST_DB_HOST/TEST_DB_PORT/TEST_DB_USER/TEST_DB_PASSWORD/TEST_DB_NAME must be set")
	}

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := db.AutoMigrate(&data.Account{}, &data.AuthSession{}, &data.Plan{}, &data.Event{}); err != nil {
		t.Fatalf("auto migrate test tables: %v", err)
	}
	return db
}

func resetEventServiceTestTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.WithContext(context.Background()).Exec("DELETE FROM events").Error; err != nil {
		t.Fatalf("clear events: %v", err)
	}
	if err := db.WithContext(context.Background()).Exec("DELETE FROM plans").Error; err != nil {
		t.Fatalf("clear plans: %v", err)
	}
	if err := db.WithContext(context.Background()).Exec("DELETE FROM auth_sessions").Error; err != nil {
		t.Fatalf("clear auth_sessions: %v", err)
	}
	if err := db.WithContext(context.Background()).Exec("DELETE FROM accounts").Error; err != nil {
		t.Fatalf("clear accounts: %v", err)
	}
}

func setServiceTestLocalTimezone(t *testing.T, loc *time.Location) {
	t.Helper()
	previous := time.Local
	time.Local = loc
	t.Cleanup(func() {
		time.Local = previous
	})
}

func (r eventRepoServiceFake) SetCover(context.Context, int32, int32, int32) (*biz.Event, error) {
	return nil, nil
}
