package data

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestEventRepoRoundTripPreservesDateOnlySemanticsAcrossReadPaths(t *testing.T) {
	setTestLocalTimezone(t, time.FixedZone("UTC+8", 8*60*60))
	repos := newEventTestReposWithDSN(t, buildEventRepoLocalDSN(t))
	plan := createEventTestPlan(t, repos.planRepo, 7, "Trips")

	created, err := repos.eventRepo.Create(context.Background(), 7, &biz.Event{
		PlanID:    plan.ID,
		Name:      "Huangshan",
		EventDate: time.Date(2026, 9, 1, 12, 34, 56, 0, time.UTC),
		Location:  "Anhui",
		NoteJSON:  `{"type":"doc","content":[]}`,
	})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}

	assertEventDateOnlyUTC(t, created.EventDate, "create")

	got, err := repos.eventRepo.GetByID(context.Background(), 7, created.ID)
	if err != nil {
		t.Fatalf("get event: %v", err)
	}
	assertEventDateOnlyUTC(t, got.EventDate, "get")

	listed, err := repos.eventRepo.ListByPlan(context.Background(), 7, plan.ID)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("expected 1 listed event, got %d", len(listed))
	}
	assertEventDateOnlyUTC(t, listed[0].EventDate, "list")

	deletedAt := time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)
	if err := repos.eventRepo.SoftDelete(context.Background(), 7, created.ID, deletedAt); err != nil {
		t.Fatalf("soft delete event: %v", err)
	}

	deleted, err := repos.eventRepo.GetDeletedByID(context.Background(), 7, created.ID)
	if err != nil {
		t.Fatalf("get deleted event: %v", err)
	}
	assertEventDateOnlyUTC(t, deleted.EventDate, "get deleted")

	deletedList, err := repos.eventRepo.ListDeleted(context.Background(), 7)
	if err != nil {
		t.Fatalf("list deleted events: %v", err)
	}
	if len(deletedList) != 1 {
		t.Fatalf("expected 1 deleted event, got %d", len(deletedList))
	}
	assertEventDateOnlyUTC(t, deletedList[0].EventDate, "list deleted")

	restored, err := repos.eventRepo.Restore(context.Background(), 7, created.ID)
	if err != nil {
		t.Fatalf("restore event: %v", err)
	}
	assertEventDateOnlyUTC(t, restored.EventDate, "restore")
}

type eventTestRepos struct {
	data      *Data
	eventRepo *EventRepo
	planRepo  *PlanRepo
}

func TestEventRepoGetDeletedByIDScopesOwnerAndDeletedVisibility(t *testing.T) {
	repos := newEventTestRepos(t)
	ownedPlan := createEventTestPlan(t, repos.planRepo, 7, "Owner 7")
	otherPlan := createEventTestPlan(t, repos.planRepo, 8, "Owner 8")
	active := createEventRecord(t, repos.eventRepo, 7, ownedPlan.ID, "Active", "")
	deleted := createEventRecord(t, repos.eventRepo, 7, ownedPlan.ID, "Deleted", "")
	otherDeleted := createEventRecord(t, repos.eventRepo, 8, otherPlan.ID, "Other Deleted", "")

	deletedAt := time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)
	if err := repos.eventRepo.SoftDelete(context.Background(), 7, deleted.ID, deletedAt); err != nil {
		t.Fatalf("soft delete owned event: %v", err)
	}
	if err := repos.eventRepo.SoftDelete(context.Background(), 8, otherDeleted.ID, deletedAt); err != nil {
		t.Fatalf("soft delete other owner event: %v", err)
	}

	got, err := repos.eventRepo.GetDeletedByID(context.Background(), 7, deleted.ID)
	if err != nil {
		t.Fatalf("get deleted event: %v", err)
	}
	if got == nil || got.ID != deleted.ID || got.OwnerID != 7 || got.DeletedAt == nil {
		t.Fatalf("unexpected deleted event: %+v", got)
	}

	activeGot, err := repos.eventRepo.GetDeletedByID(context.Background(), 7, active.ID)
	if err != nil {
		t.Fatalf("get active event via deleted lookup: %v", err)
	}
	if activeGot != nil {
		t.Fatalf("expected active event to be hidden from deleted lookup, got %+v", activeGot)
	}

	crossOwner, err := repos.eventRepo.GetDeletedByID(context.Background(), 8, deleted.ID)
	if err != nil {
		t.Fatalf("cross-owner deleted lookup: %v", err)
	}
	if crossOwner != nil {
		t.Fatalf("expected cross-owner deleted lookup to be filtered out, got %+v", crossOwner)
	}
}

func TestEventRepoListDeletedReturnsOnlyOwnedDeletedEvents(t *testing.T) {
	repos := newEventTestRepos(t)
	ownedPlan := createEventTestPlan(t, repos.planRepo, 7, "Owner 7")
	otherPlan := createEventTestPlan(t, repos.planRepo, 8, "Owner 8")
	olderDeleted := createEventRecord(t, repos.eventRepo, 7, ownedPlan.ID, "Older Deleted", "")
	newerDeleted := createEventRecord(t, repos.eventRepo, 7, ownedPlan.ID, "Newer Deleted", "")
	_ = createEventRecord(t, repos.eventRepo, 7, ownedPlan.ID, "Owned Active", "")
	otherDeleted := createEventRecord(t, repos.eventRepo, 8, otherPlan.ID, "Other Deleted", "")

	if err := repos.eventRepo.SoftDelete(context.Background(), 7, olderDeleted.ID, time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("soft delete older event: %v", err)
	}
	if err := repos.eventRepo.SoftDelete(context.Background(), 7, newerDeleted.ID, time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("soft delete newer event: %v", err)
	}
	if err := repos.eventRepo.SoftDelete(context.Background(), 8, otherDeleted.ID, time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("soft delete other owner event: %v", err)
	}

	got, err := repos.eventRepo.ListDeleted(context.Background(), 7)
	if err != nil {
		t.Fatalf("list deleted events: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 deleted events, got %d: %+v", len(got), got)
	}
	if got[0].ID != newerDeleted.ID || got[1].ID != olderDeleted.ID {
		t.Fatalf("unexpected deleted order: %+v", got)
	}
	for _, item := range got {
		if item.OwnerID != 7 || item.DeletedAt == nil {
			t.Fatalf("unexpected deleted item: %+v", item)
		}
	}
}

func TestEventRepoRestoreClearsDeletedState(t *testing.T) {
	repos := newEventTestRepos(t)
	plan := createEventTestPlan(t, repos.planRepo, 7, "Trips")
	deleted := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Deleted", "")

	if err := repos.eventRepo.SoftDelete(context.Background(), 7, deleted.ID, time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("soft delete event: %v", err)
	}

	restored, err := repos.eventRepo.Restore(context.Background(), 7, deleted.ID)
	if err != nil {
		t.Fatalf("restore deleted event: %v", err)
	}
	if restored == nil || restored.ID != deleted.ID || restored.PlanID != plan.ID || restored.DeletedAt != nil {
		t.Fatalf("unexpected restored event: %+v", restored)
	}

	deletedLookup, err := repos.eventRepo.GetDeletedByID(context.Background(), 7, deleted.ID)
	if err != nil {
		t.Fatalf("get deleted event after restore: %v", err)
	}
	if deletedLookup != nil {
		t.Fatalf("expected restored event to leave recycle bin, got %+v", deletedLookup)
	}
}

func TestEventRepoPermanentlyDeleteRemovesOnlyDeletedRow(t *testing.T) {
	repos := newEventTestRepos(t)
	plan := createEventTestPlan(t, repos.planRepo, 7, "Trips")
	deleted := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Deleted", "")
	active := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Active", "")

	if err := repos.eventRepo.SoftDelete(context.Background(), 7, deleted.ID, time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("soft delete event: %v", err)
	}

	if err := repos.eventRepo.PermanentlyDelete(context.Background(), 7, deleted.ID); err != nil {
		t.Fatalf("permanently delete event: %v", err)
	}

	gotDeleted, err := repos.eventRepo.GetDeletedByID(context.Background(), 7, deleted.ID)
	if err != nil {
		t.Fatalf("get deleted after permanent delete: %v", err)
	}
	if gotDeleted != nil {
		t.Fatalf("expected permanently deleted event to be gone, got %+v", gotDeleted)
	}

	gotActive, err := repos.eventRepo.GetByID(context.Background(), 7, active.ID)
	if err != nil {
		t.Fatalf("get active event after permanent delete: %v", err)
	}
	if gotActive == nil || gotActive.ID != active.ID {
		t.Fatalf("expected active sibling event to remain, got %+v", gotActive)
	}
}

func TestEventRepoPermanentlyDeleteDetachesIssuedUploadForCleanup(t *testing.T) {
	repos := newEventTestRepos(t)
	plan := createEventTestPlan(t, repos.planRepo, 7, "Trips")
	event := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Has pending upload", "")
	sessionRepo := NewMediaUploadSessionRepo(repos.data, log.NewStdLogger(io.Discard)).(*MediaUploadSessionRepo)
	const objectKey = "lifevault/test/accounts/7/events/pending/original/photo.jpg"
	_, err := sessionRepo.Create(context.Background(), &biz.MediaUploadSession{
		ID:           "pending-event-delete",
		OwnerID:      7,
		EventID:      event.ID,
		ObjectKey:    objectKey,
		OriginalName: "photo.jpg",
		MimeType:     "image/jpeg",
		MediaType:    biz.MediaTypeImage,
		SizeBytes:    1024,
		Fingerprint:  strings.Repeat("a", 64),
		Status:       biz.MediaUploadSessionStatusIssued,
		ExpiresAt:    time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("create upload session: %v", err)
	}
	if err := repos.eventRepo.SoftDelete(context.Background(), 7, event.ID, time.Now().UTC()); err != nil {
		t.Fatalf("soft delete event: %v", err)
	}

	if err := repos.eventRepo.PermanentlyDelete(context.Background(), 7, event.ID); err != nil {
		t.Fatalf("permanently delete event: %v", err)
	}
	retained, err := sessionRepo.GetByID(context.Background(), 7, "pending-event-delete")
	if err != nil {
		t.Fatalf("load retained upload session: %v", err)
	}
	if retained == nil || retained.EventID != 0 || retained.Status != biz.MediaUploadSessionStatusCancelled || retained.ObjectKey != objectKey {
		t.Fatalf("expected cancelled detached session to retain cleanup key, got %+v", retained)
	}
}

func TestEventRepoCreateMissingPlanDoesNotMapChildForeignKeyFailureToPlanNotEmpty(t *testing.T) {
	repos := newEventTestRepos(t)

	created, err := repos.eventRepo.Create(context.Background(), 7, &biz.Event{
		PlanID:    99999,
		Name:      "Missing Plan",
		EventDate: time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC),
		Location:  "Anhui",
	})

	if created != nil {
		t.Fatalf("expected nil event, got %+v", created)
	}
	if err == nil {
		t.Fatal("expected foreign key error, got nil")
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInternal.Code {
		t.Fatalf("expected ErrInternal for child-side 1452 create, got %+v", got)
	}
}

func TestEventRepoMoveMissingPlanDoesNotMapChildForeignKeyFailureToPlanNotEmpty(t *testing.T) {
	repos := newEventTestRepos(t)
	plan := createEventTestPlan(t, repos.planRepo, 7, "Trips")
	event := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Move Me", "")

	moved, err := repos.eventRepo.Move(context.Background(), 7, event.ID, 99999)

	if moved != nil {
		t.Fatalf("expected nil event, got %+v", moved)
	}
	if err == nil {
		t.Fatal("expected foreign key error, got nil")
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInternal.Code {
		t.Fatalf("expected ErrInternal for child-side 1452 move, got %+v", got)
	}
}

func TestEventRepoCreatePersistsEmptyNoteJSONAsNull(t *testing.T) {
	repos := newEventTestRepos(t)
	plan := createEventTestPlan(t, repos.planRepo, 7, "Trips")

	created, err := repos.eventRepo.Create(context.Background(), 7, &biz.Event{
		PlanID:    plan.ID,
		Name:      "Huangshan",
		EventDate: time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC),
		Location:  "Anhui",
	})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}

	var rawNote any
	row := repos.data.db.WithContext(context.Background()).
		Table("events").
		Select("note_json").
		Where("id = ?", uint64(created.ID)).
		Row()
	if err := row.Scan(&rawNote); err != nil {
		t.Fatalf("scan raw note_json: %v", err)
	}
	if rawNote != nil {
		t.Fatalf("expected SQL NULL note_json, got %#v", rawNote)
	}

	got, err := repos.eventRepo.GetByID(context.Background(), 7, created.ID)
	if err != nil {
		t.Fatalf("get created event: %v", err)
	}
	if got == nil || got.NoteJSON != "" {
		t.Fatalf("expected empty note json after round trip, got %+v", got)
	}
}

func TestEventRepoUpdateClearsNoteJSONToNull(t *testing.T) {
	repos := newEventTestRepos(t)
	plan := createEventTestPlan(t, repos.planRepo, 7, "Trips")
	created := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Huangshan", `{"type":"doc","content":[]}`)

	updated, err := repos.eventRepo.Update(context.Background(), 7, &biz.Event{
		ID:        created.ID,
		PlanID:    plan.ID,
		Name:      "Huangshan Updated",
		EventDate: time.Date(2026, 9, 2, 8, 0, 0, 0, time.UTC),
		Location:  "Hefei",
		NoteJSON:  "",
	})
	if err != nil {
		t.Fatalf("update event: %v", err)
	}
	if updated.NoteJSON != "" {
		t.Fatalf("expected empty note json in updated event, got %+v", updated)
	}

	var rawNote any
	row := repos.data.db.WithContext(context.Background()).
		Table("events").
		Select("note_json").
		Where("id = ?", uint64(created.ID)).
		Row()
	if err := row.Scan(&rawNote); err != nil {
		t.Fatalf("scan raw note_json: %v", err)
	}
	if rawNote != nil {
		t.Fatalf("expected SQL NULL note_json after update, got %#v", rawNote)
	}
}

func TestEventRepoGetByIDScopesOwner(t *testing.T) {
	repos := newEventTestRepos(t)
	plan := createEventTestPlan(t, repos.planRepo, 7, "Owner 7")
	otherPlan := createEventTestPlan(t, repos.planRepo, 8, "Owner 8")
	owned := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Owned Event", "")
	_ = createEventRecord(t, repos.eventRepo, 8, otherPlan.ID, "Other Event", "")

	got, err := repos.eventRepo.GetByID(context.Background(), 7, owned.ID)
	if err != nil {
		t.Fatalf("get owned event: %v", err)
	}
	if got == nil || got.OwnerID != 7 || got.ID != owned.ID {
		t.Fatalf("unexpected owned event: %+v", got)
	}

	crossOwner, err := repos.eventRepo.GetByID(context.Background(), 8, owned.ID)
	if err != nil {
		t.Fatalf("cross-owner lookup: %v", err)
	}
	if crossOwner != nil {
		t.Fatalf("expected cross-owner lookup to be filtered out, got %+v", crossOwner)
	}
}

func TestPlanRepoCountEventsExcludesSoftDeletedEventsByDefault(t *testing.T) {
	repos := newEventTestRepos(t)
	plan := createEventTestPlan(t, repos.planRepo, 7, "Trips")
	active := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Active", "")
	deleted := createEventRecord(t, repos.eventRepo, 7, plan.ID, "Deleted", "")
	otherPlan := createEventTestPlan(t, repos.planRepo, 7, "Other")
	_ = createEventRecord(t, repos.eventRepo, 7, otherPlan.ID, "Other Plan", "")

	deletedAt := time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)
	if err := repos.eventRepo.SoftDelete(context.Background(), 7, deleted.ID, deletedAt); err != nil {
		t.Fatalf("soft delete event: %v", err)
	}

	activeCount, err := repos.planRepo.CountEvents(context.Background(), 7, plan.ID, false)
	if err != nil {
		t.Fatalf("count active events: %v", err)
	}
	if activeCount != 1 {
		t.Fatalf("expected active count 1, got %d", activeCount)
	}

	allCount, err := repos.planRepo.CountEvents(context.Background(), 7, plan.ID, true)
	if err != nil {
		t.Fatalf("count all events: %v", err)
	}
	if allCount != 2 {
		t.Fatalf("expected all count 2, got %d", allCount)
	}

	got, err := repos.eventRepo.GetByID(context.Background(), 7, active.ID)
	if err != nil {
		t.Fatalf("get active event: %v", err)
	}
	if got == nil || got.ID != active.ID {
		t.Fatalf("unexpected active event after counts: %+v", got)
	}
}

func newEventTestRepos(t *testing.T) *eventTestRepos {
	t.Helper()

	db := openAccountTestDB(t)
	return newEventTestReposWithDB(t, db)
}

func newEventTestReposWithDSN(t *testing.T, dsn string) *eventTestRepos {
	t.Helper()

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := db.AutoMigrate(&Account{}, &AuthSession{}, &Plan{}, &Event{}); err != nil {
		t.Fatalf("auto migrate test tables: %v", err)
	}
	return newEventTestReposWithDB(t, db)
}

func newEventTestReposWithDB(t *testing.T, db *gorm.DB) *eventTestRepos {
	t.Helper()
	if err := db.AutoMigrate(&MediaUploadSession{}); err != nil {
		t.Fatalf("auto migrate upload session table: %v", err)
	}
	logger := log.NewStdLogger(io.Discard)
	data := &Data{
		log: log.NewHelper(logger),
		db:  db,
	}
	resetPlanTestTables(t, data)

	return &eventTestRepos{
		data:      data,
		eventRepo: NewEventRepo(data, logger).(*EventRepo),
		planRepo:  NewPlanRepo(data, logger).(*PlanRepo),
	}
}

func buildEventRepoLocalDSN(t *testing.T) string {
	t.Helper()

	source := os.Getenv("TEST_DB_SOURCE")
	host := os.Getenv("TEST_DB_HOST")
	port := os.Getenv("TEST_DB_PORT")
	user := os.Getenv("TEST_DB_USER")
	password := os.Getenv("TEST_DB_PASSWORD")
	name := os.Getenv("TEST_DB_NAME")

	switch {
	case strings.TrimSpace(source) != "":
		t.Skip("skip local-timezone mysql integration test: TEST_DB_SOURCE does not guarantee loc=Local")
	case host != "" && port != "" && user != "" && password != "" && name != "":
		return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local", user, password, host, port, name)
	default:
		t.Skip("skip mysql integration test: TEST_DB_HOST/TEST_DB_PORT/TEST_DB_USER/TEST_DB_PASSWORD/TEST_DB_NAME must be set")
	}
	return ""
}

func createEventTestPlan(t *testing.T, repo *PlanRepo, ownerID int32, name string) *biz.Plan {
	t.Helper()

	plan, err := repo.Create(context.Background(), ownerID, &biz.Plan{
		Name:        name,
		Description: name + "-desc",
	})
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	return plan
}

func createEventRecord(t *testing.T, repo *EventRepo, ownerID int32, planID int32, name string, noteJSON string) *biz.Event {
	t.Helper()

	event, err := repo.Create(context.Background(), ownerID, &biz.Event{
		PlanID:    planID,
		Name:      name,
		EventDate: time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC),
		Location:  "Anhui",
		NoteJSON:  noteJSON,
	})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}
	return event
}

func setTestLocalTimezone(t *testing.T, loc *time.Location) {
	t.Helper()
	previous := time.Local
	time.Local = loc
	t.Cleanup(func() {
		time.Local = previous
	})
}

func assertEventDateOnlyUTC(t *testing.T, got time.Time, label string) {
	t.Helper()
	if got.Format("2006-01-02") != "2026-09-01" {
		t.Fatalf("%s event_date drifted: got %s", label, got.Format(time.RFC3339))
	}
	if got.Location() != time.UTC {
		t.Fatalf("%s event_date location: got %s want UTC", label, got.Location())
	}
	if got.Hour() != 0 || got.Minute() != 0 || got.Second() != 0 || got.Nanosecond() != 0 {
		t.Fatalf("%s event_date not normalized to UTC midnight: %s", label, got.Format(time.RFC3339Nano))
	}
}
