package data

import (
	"context"
	"io"
	"math"
	"testing"
	"time"

	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

type planTestRepos struct {
	data     *Data
	planRepo *PlanRepo
}

func TestPlanRepoDeleteRejectsActiveEvents(t *testing.T) {
	repos := newPlanTestRepos(t)
	eventRepos := newEventTestRepos(t)
	plan := createEventTestPlan(t, eventRepos.planRepo, 7, "Trips")
	createEventRecord(t, eventRepos.eventRepo, 7, plan.ID, "Active", "")

	err := repos.planRepo.Delete(context.Background(), 7, plan.ID)
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrPlanNotEmpty.Code {
		t.Fatalf("expected ErrPlanNotEmpty, got %v", err)
	}
}

func TestPlanRepoDeleteRejectsSoftDeletedEvents(t *testing.T) {
	repos := newPlanTestRepos(t)
	eventRepos := newEventTestRepos(t)
	plan := createEventTestPlan(t, eventRepos.planRepo, 7, "Trips")
	deleted := createEventRecord(t, eventRepos.eventRepo, 7, plan.ID, "Deleted", "")
	if err := eventRepos.eventRepo.SoftDelete(context.Background(), 7, deleted.ID, time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("soft delete event: %v", err)
	}

	err := repos.planRepo.Delete(context.Background(), 7, plan.ID)
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrPlanNotEmpty.Code {
		t.Fatalf("expected ErrPlanNotEmpty, got %v", err)
	}
}

func TestPlanRepoDeleteMapsParentForeignKeyFailureToPlanNotEmpty(t *testing.T) {
	repos := newPlanTestRepos(t)
	plan, err := repos.planRepo.Create(context.Background(), 7, &biz.Plan{
		Name:        "Injected FK failure",
		Description: "desc",
	})
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	installPlanDeleteErrorCallback(t, repos.data.db, &mysqlDriver.MySQLError{
		Number:  1451,
		Message: "Cannot delete or update a parent row: a foreign key constraint fails",
	})

	err = repos.planRepo.Delete(context.Background(), 7, plan.ID)
	if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrPlanNotEmpty.Code {
		t.Fatalf("expected ErrPlanNotEmpty for delete FK 1451, got %v", err)
	}
}

func TestIsParentDeleteForeignKeyErrorOnlyMatches1451(t *testing.T) {
	if !isParentDeleteForeignKeyError(&mysqlDriver.MySQLError{Number: 1451}) {
		t.Fatal("expected 1451 to be treated as parent delete foreign key error")
	}
	if isParentDeleteForeignKeyError(&mysqlDriver.MySQLError{Number: 1452}) {
		t.Fatal("did not expect 1452 child foreign key error to be treated as parent delete foreign key error")
	}
}

func TestPlanRepoDeleteSucceedsWhenPlanHasNoEvents(t *testing.T) {
	repos := newPlanTestRepos(t)
	plan, err := repos.planRepo.Create(context.Background(), 7, &biz.Plan{
		Name:        "Empty Plan",
		Description: "desc",
	})
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}

	if err := repos.planRepo.Delete(context.Background(), 7, plan.ID); err != nil {
		t.Fatalf("delete empty plan: %v", err)
	}

	got, err := repos.planRepo.GetByID(context.Background(), 7, plan.ID)
	if err != nil {
		t.Fatalf("get deleted plan: %v", err)
	}
	if got != nil {
		t.Fatalf("expected deleted plan to be gone, got %+v", got)
	}
}

func TestEventModelAutoMigrateCreatesPlanForeignKeyConstraint(t *testing.T) {
	repos := newPlanTestRepos(t)
	if !repos.data.db.Migrator().HasConstraint(&Event{}, "Plan") {
		t.Fatal("expected events.plan_id foreign key constraint to exist after AutoMigrate")
	}
}

func TestPlanRepoGetByIDScopesOwner(t *testing.T) {
	repos := newPlanTestRepos(t)

	owned, err := repos.planRepo.Create(context.Background(), 7, &biz.Plan{
		Name:        "Owned Plan",
		Description: "owner-7",
	})
	if err != nil {
		t.Fatalf("create owned plan: %v", err)
	}
	if _, err := repos.planRepo.Create(context.Background(), 8, &biz.Plan{
		Name:        "Other Plan",
		Description: "owner-8",
	}); err != nil {
		t.Fatalf("create other owner plan: %v", err)
	}

	got, err := repos.planRepo.GetByID(context.Background(), 7, owned.ID)
	if err != nil {
		t.Fatalf("get owned plan: %v", err)
	}
	if got == nil || got.OwnerID != 7 || got.ID != owned.ID {
		t.Fatalf("unexpected owned plan: %+v", got)
	}

	crossOwner, err := repos.planRepo.GetByID(context.Background(), 8, owned.ID)
	if err != nil {
		t.Fatalf("cross-owner lookup: %v", err)
	}
	if crossOwner != nil {
		t.Fatalf("expected cross-owner lookup to be filtered out, got %+v", crossOwner)
	}
}

func TestPlanRepoListScopesOwnerAndSortsByUpdatedAtDescIDDesc(t *testing.T) {
	repos := newPlanTestRepos(t)
	now := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)

	older, err := repos.planRepo.Create(context.Background(), 7, &biz.Plan{
		Name:        "Older",
		Description: "older",
	})
	if err != nil {
		t.Fatalf("create older plan: %v", err)
	}
	newerLowID, err := repos.planRepo.Create(context.Background(), 7, &biz.Plan{
		Name:        "Newer Low ID",
		Description: "newer-low",
	})
	if err != nil {
		t.Fatalf("create newer low id plan: %v", err)
	}
	newerHighID, err := repos.planRepo.Create(context.Background(), 7, &biz.Plan{
		Name:        "Newer High ID",
		Description: "newer-high",
	})
	if err != nil {
		t.Fatalf("create newer high id plan: %v", err)
	}
	if _, err := repos.planRepo.Create(context.Background(), 8, &biz.Plan{
		Name:        "Other Owner",
		Description: "other-owner",
	}); err != nil {
		t.Fatalf("create other owner plan: %v", err)
	}

	if err := forcePlanUpdatedAt(t, repos.data, older.ID, 7, now.Add(-2*time.Hour)); err != nil {
		t.Fatalf("force older updated_at: %v", err)
	}
	if err := forcePlanUpdatedAt(t, repos.data, newerLowID.ID, 7, now); err != nil {
		t.Fatalf("force newer low id updated_at: %v", err)
	}
	if err := forcePlanUpdatedAt(t, repos.data, newerHighID.ID, 7, now); err != nil {
		t.Fatalf("force newer high id updated_at: %v", err)
	}

	got, err := repos.planRepo.List(context.Background(), 7)
	if err != nil {
		t.Fatalf("list owner plans: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 owner plans, got %d: %+v", len(got), got)
	}
	if got[0].ID != newerHighID.ID || got[1].ID != newerLowID.ID || got[2].ID != older.ID {
		t.Fatalf("unexpected order: %+v", got)
	}
	for _, item := range got {
		if item.OwnerID != 7 {
			t.Fatalf("expected only owner 7 plans, got %+v", item)
		}
	}
}

func TestPlanRepoAutoMigrateCreatesTableAndOwnerUpdatedIndex(t *testing.T) {
	repos := newPlanTestRepos(t)

	if !repos.data.db.Migrator().HasTable(&Plan{}) {
		t.Fatal("expected plans table to exist after test DB AutoMigrate")
	}
	if !repos.data.db.Migrator().HasIndex(&Plan{}, "idx_plans_owner_updated") {
		t.Fatal("expected idx_plans_owner_updated to exist after test DB AutoMigrate")
	}
}

func TestPlanRepoGetByIDConvertsGormErrors(t *testing.T) {
	repos := newPlanTestRepos(t)
	installPlanQueryErrorCallback(t, repos.data.db)

	got, err := repos.planRepo.GetByID(context.Background(), 7, 1)

	if got != nil {
		t.Fatalf("expected nil plan, got %+v", got)
	}
	httpErr := httpErrors.FromError(err)
	if httpErr == nil || httpErr.Code != httpErrors.ErrDuplicate.Code {
		t.Fatalf("expected duplicate error conversion, got %+v", err)
	}
}

func TestPlanRepoListConvertsGormErrors(t *testing.T) {
	repos := newPlanTestRepos(t)
	installPlanQueryErrorCallback(t, repos.data.db)

	got, err := repos.planRepo.List(context.Background(), 7)

	if got != nil {
		t.Fatalf("expected nil plans, got %+v", got)
	}
	httpErr := httpErrors.FromError(err)
	if httpErr == nil || httpErr.Code != httpErrors.ErrDuplicate.Code {
		t.Fatalf("expected duplicate error conversion, got %+v", err)
	}
}

func TestConvertRepoErrorMapsDuplicatedKey(t *testing.T) {
	httpErr := httpErrors.FromError(convertRepoError(gorm.ErrDuplicatedKey))
	if httpErr == nil || httpErr.Code != httpErrors.ErrDuplicate.Code {
		t.Fatalf("expected duplicate code, got %+v", httpErr)
	}
}

func TestNarrowInt64ToInt32RejectsOverflow(t *testing.T) {
	value, err := narrowInt64ToInt32(math.MaxInt32, "events.count")
	if err != nil {
		t.Fatalf("unexpected error at max int32: %v", err)
	}
	if value != math.MaxInt32 {
		t.Fatalf("unexpected narrowed value: got %d want %d", value, math.MaxInt32)
	}

	_, err = narrowInt64ToInt32(math.MaxInt32+1, "events.count")
	if err == nil {
		t.Fatal("expected overflow error, got nil")
	}
	httpErr := httpErrors.FromError(err)
	if httpErr == nil || httpErr.Code != httpErrors.ErrInternal.Code {
		t.Fatalf("expected internal overflow error, got %+v", err)
	}
}

func newPlanTestRepos(t *testing.T) *planTestRepos {
	t.Helper()

	db := openAccountTestDB(t)
	logger := log.NewStdLogger(io.Discard)
	data := &Data{
		log: log.NewHelper(logger),
		db:  db,
	}
	resetPlanTestTables(t, data)

	return &planTestRepos{
		data:     data,
		planRepo: NewPlanRepo(data, logger).(*PlanRepo),
	}
}

func resetPlanTestTables(t *testing.T, data *Data) {
	t.Helper()

	// Media rows and upload sessions reference events with ON DELETE RESTRICT.
	// Clear whichever media tables exist before clearing events so these tests
	// can share a database regardless of which repository fixture migrated them.
	if data.db.Migrator().HasTable(&MediaProcessingJob{}) {
		if err := data.db.WithContext(context.Background()).Exec("DELETE FROM media_processing_jobs").Error; err != nil {
			t.Fatalf("clear media processing jobs: %v", err)
		}
	}
	if data.db.Migrator().HasTable(&MediaUploadSession{}) {
		if err := data.db.WithContext(context.Background()).Exec("DELETE FROM media_upload_sessions").Error; err != nil {
			t.Fatalf("clear media upload sessions: %v", err)
		}
	}
	if data.db.Migrator().HasTable(&Media{}) {
		if err := data.db.WithContext(context.Background()).Exec("DELETE FROM media").Error; err != nil {
			t.Fatalf("clear media: %v", err)
		}
	}

	if err := data.db.WithContext(context.Background()).Exec("DELETE FROM events").Error; err != nil {
		t.Fatalf("clear events: %v", err)
	}
	if err := data.db.WithContext(context.Background()).Exec("DELETE FROM plans").Error; err != nil {
		t.Fatalf("clear plans: %v", err)
	}
	if err := data.db.WithContext(context.Background()).Exec("DELETE FROM auth_sessions").Error; err != nil {
		t.Fatalf("clear auth_sessions: %v", err)
	}
	if err := data.db.WithContext(context.Background()).Exec("DELETE FROM accounts").Error; err != nil {
		t.Fatalf("clear accounts: %v", err)
	}
}

func forcePlanUpdatedAt(t *testing.T, data *Data, planID int32, ownerID int32, updatedAt time.Time) error {
	t.Helper()
	return data.db.WithContext(context.Background()).
		Model(&Plan{}).
		Where("id = ? AND owner_id = ?", uint64(planID), uint64(ownerID)).
		Update("updated_at", updatedAt).Error
}

func installPlanQueryErrorCallback(t *testing.T, db *gorm.DB) {
	t.Helper()

	const callbackName = "lifevault_test:force_plan_query_error"
	db.Callback().Query().Remove(callbackName)
	if err := db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "plans" {
			_ = tx.AddError(gorm.ErrDuplicatedKey)
		}
	}); err != nil {
		t.Fatalf("register plan query callback: %v", err)
	}
	t.Cleanup(func() {
		db.Callback().Query().Remove(callbackName)
	})
}

func installPlanDeleteErrorCallback(t *testing.T, db *gorm.DB, err error) {
	t.Helper()

	const callbackName = "lifevault_test:force_plan_delete_error"
	db.Callback().Delete().Remove(callbackName)
	if regErr := db.Callback().Delete().Before("gorm:delete").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "plans" {
			_ = tx.AddError(err)
		}
	}); regErr != nil {
		t.Fatalf("register plan delete callback: %v", regErr)
	}
	t.Cleanup(func() {
		db.Callback().Delete().Remove(callbackName)
	})
}
