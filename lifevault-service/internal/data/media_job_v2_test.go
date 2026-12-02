package data

import (
	"context"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/data/migrations"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMediaJobFinalFailurePersistsInMySQL84(t *testing.T) {
	r := newMigrationBackedMediaRepos(t)
	if !r.data.db.Migrator().HasColumn(&MediaProcessingJob{}, "lease_token") {
		sql, err := os.ReadFile("migrations/0009_media_processing_v2.sql")
		if err != nil {
			t.Fatal(err)
		}
		if err := r.data.db.Exec(string(sql)).Error; err != nil {
			t.Fatal(err)
		}
	}
	var version, mode string
	if err := r.data.db.Raw("SELECT VERSION()").Scan(&version).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(version, "8.4.") {
		t.Fatalf("MySQL 8.4 required, got %s", version)
	}
	if err := r.data.db.Raw("SELECT @@SESSION.sql_mode").Scan(&mode).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mode, "STRICT_TRANS_TABLES") || !strings.Contains(mode, "NO_ZERO_DATE") {
		t.Fatalf("strict mode required: %s", mode)
	}
	event := createMediaTestEvent(t, r, 7, "failure")
	media := createMediaRecord(t, r.mediaRepo, 7, event.ID, "failure", nil, nil)
	now := time.Now().UTC()
	job, err := r.mediaJobRepo.CreateIfAbsent(context.Background(), 7, &biz.MediaProcessingJob{MediaID: media.ID, JobType: "image_thumbnail", Status: "running", Attempts: 2, MaxAttempts: 3, NextRunAt: now, LockedAt: &now, LockedBy: "regression"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.mediaJobRepo.MarkFailed(context.Background(), 7, job.ID, "regression", "decode failed", now, nil)
	if err != nil {
		t.Fatalf("final failure must persist under strict MySQL 8.4: %v", err)
	}
	if result.Status != "failed" || result.LockedAt != nil || result.LockedBy != "" {
		t.Fatalf("not terminal: %+v", result)
	}
	var count int64
	if err := r.data.db.Table("media_processing_jobs").Where("id = ? AND next_run_at IS NULL", job.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("terminal retry time must be NULL")
	}
}

func TestV2LeaseCountsBeforeWorkAndNeverReclaimsExhaustedJob(t *testing.T) {
	r := newMigrationBackedMediaRepos(t)
	event := createMediaTestEvent(t, r, 7, "lease")
	media := createMediaRecord(t, r.mediaRepo, 7, event.ID, "lease", nil, nil)
	_, err := r.mediaJobRepo.CreateIfAbsent(context.Background(), 7, &biz.MediaProcessingJob{MediaID: media.ID, JobType: "media_process_v2", Status: "pending", MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	for attempt := int32(1); attempt <= 3; attempt++ {
		lease, err := r.mediaJobRepo.AcquireMediaLease(context.Background(), 7, "worker", time.Minute)
		if err != nil || lease == nil {
			t.Fatalf("acquire: %+v %v", lease, err)
		}
		if lease.Attempts != attempt || lease.LeaseToken == "" {
			t.Fatalf("attempt must persist before work: %+v", lease)
		}
		// Simulate process death, including a lost final-failure write on attempt 3.
		if err := r.data.db.Exec("UPDATE media_processing_jobs SET lease_expires_at = UTC_TIMESTAMP(3) - INTERVAL 1 SECOND WHERE id = ?", lease.ID).Error; err != nil {
			t.Fatal(err)
		}
		if err := r.mediaJobRepo.RecoverMediaLeases(context.Background(), 7); err != nil {
			t.Fatal(err)
		}
		if attempt < 3 {
			var status string
			r.data.db.Raw("SELECT status FROM media_processing_jobs WHERE id = ?", lease.ID).Scan(&status)
			if status != "retry_wait" {
				t.Fatalf("must back off, got %s", status)
			}
			r.data.db.Exec("UPDATE media_processing_jobs SET next_run_at = UTC_TIMESTAMP(3) - INTERVAL 1 SECOND WHERE id = ?", lease.ID)
			if err := r.mediaJobRepo.RecoverMediaLeases(context.Background(), 7); err != nil {
				t.Fatal(err)
			}
		}
	}
	lease, err := r.mediaJobRepo.AcquireMediaLease(context.Background(), 7, "worker", time.Minute)
	if err != nil || lease != nil {
		t.Fatalf("fourth attempt forbidden: %+v %v", lease, err)
	}
	got, err := r.mediaRepo.GetByID(context.Background(), 7, media.ID)
	if err != nil || got.ProcessingStatus != "failed" {
		t.Fatalf("media must fail atomically: %+v %v", got, err)
	}
}

func TestV2LeaseCompletionIsAtomicAndFenced(t *testing.T) {
	r := newMigrationBackedMediaRepos(t)
	ctx := context.Background()
	event := createMediaTestEvent(t, r, 7, "atomic")
	media := createMediaRecord(t, r.mediaRepo, 7, event.ID, "atomic", nil, nil)
	_, err := r.mediaJobRepo.CreateIfAbsent(ctx, 7, &biz.MediaProcessingJob{MediaID: media.ID, JobType: "media_process_v2", Status: "pending", MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	lease, err := r.mediaJobRepo.AcquireMediaLease(ctx, 7, "worker", time.Minute)
	if err != nil || lease == nil {
		t.Fatalf("lease: %v", err)
	}
	if err := r.mediaJobRepo.SetMediaLeaseResult(ctx, 7, lease.ID, lease.LeaseToken, "derived/v2/test/thumbnail.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := r.mediaJobRepo.CompleteMediaLease(ctx, 7, lease.ID, "stale-token", "etag", 100); err == nil {
		t.Fatal("stale token accepted")
	}
	if err := r.data.db.Exec("ALTER TABLE media ADD CONSTRAINT v2_fail_media_update CHECK (processing_status <> 'ready')").Error; err != nil {
		t.Fatal(err)
	}
	constraintPresent := true
	t.Cleanup(func() {
		if constraintPresent {
			r.data.db.Exec("ALTER TABLE media DROP CHECK v2_fail_media_update")
		}
	})
	if err := r.mediaJobRepo.CompleteMediaLease(ctx, 7, lease.ID, lease.LeaseToken, "etag", 100); err == nil {
		t.Fatal("expected injected write failure")
	}
	var status string
	r.data.db.Raw("SELECT status FROM media_processing_jobs WHERE id=?", lease.ID).Scan(&status)
	if status != "running" {
		t.Fatalf("job half committed: %s", status)
	}
	if err := r.data.db.Exec("ALTER TABLE media DROP CHECK v2_fail_media_update").Error; err != nil {
		t.Fatal(err)
	}
	constraintPresent = false
	if err := r.mediaJobRepo.CompleteMediaLease(ctx, 7, lease.ID, lease.LeaseToken, "etag", 100); err != nil {
		t.Fatal(err)
	}
	got, err := r.mediaRepo.GetByID(ctx, 7, media.ID)
	if err != nil || got.ProcessingStatus != "ready" || got.ThumbnailKey != "derived/v2/test/thumbnail.jpg" {
		t.Fatalf("completion: %+v %v", got, err)
	}
	next, err := r.mediaJobRepo.AcquireMediaLease(ctx, 7, "another", time.Minute)
	if err != nil || next != nil {
		t.Fatalf("success reclaimed: %+v %v", next, err)
	}
}

func TestV2ConcurrentClaimHasOneWinnerAndExpiredTokenCannotRenew(t *testing.T) {
	r := newMigrationBackedMediaRepos(t)
	ctx := context.Background()
	event := createMediaTestEvent(t, r, 7, "concurrent")
	m := createMediaRecord(t, r.mediaRepo, 7, event.ID, "concurrent", nil, nil)
	_, err := r.mediaJobRepo.CreateIfAbsent(ctx, 7, &biz.MediaProcessingJob{MediaID: m.ID, JobType: "media_process_v2", Status: "pending", MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan *biz.MediaLease, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			lease, err := r.mediaJobRepo.AcquireMediaLease(ctx, 7, "worker", time.Minute)
			results <- lease
			errs <- err
		}()
	}
	var winner *biz.MediaLease
	wins := 0
	for i := 0; i < 2; i++ {
		lease := <-results
		if lease != nil {
			wins++
			winner = lease
		}
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("winners=%d", wins)
	}
	if err := r.data.db.Exec("UPDATE media_processing_jobs SET lease_expires_at=UTC_TIMESTAMP(3)-INTERVAL 1 SECOND WHERE id=?", winner.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.mediaJobRepo.RenewMediaLease(ctx, 7, winner.ID, winner.LeaseToken, time.Minute); err == nil {
		t.Fatal("expired token renewed")
	}
}

func TestDeletedMediaPausesRetryableLeaseAndRestoreRequeuesIt(t *testing.T) {
	r := newMigrationBackedMediaRepos(t)
	ctx := context.Background()
	event := createMediaTestEvent(t, r, 7, "paused-restore")
	media := createMediaRecord(t, r.mediaRepo, 7, event.ID, "paused-restore", nil, nil)
	_, err := r.mediaJobRepo.CreateIfAbsent(ctx, 7, &biz.MediaProcessingJob{
		MediaID: media.ID, JobType: biz.MediaJobTypeProcessV2, Status: biz.MediaJobStatusPending,
		Attempts: 0, MaxAttempts: 3, NextRunAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	terminalMedia := createMediaRecord(t, r.mediaRepo, 7, event.ID, "terminal-restore", nil, nil)
	terminalJob, err := r.mediaJobRepo.CreateIfAbsent(ctx, 7, &biz.MediaProcessingJob{
		MediaID: terminalMedia.ID, JobType: biz.MediaJobTypeProcessV2, Status: biz.MediaJobStatusFailed,
		Attempts: 3, MaxAttempts: 3, LastError: "invalid source",
	})
	if err != nil {
		t.Fatal(err)
	}

	lease, err := r.mediaJobRepo.AcquireMediaLease(ctx, 7, "paused-restore-test", time.Minute)
	if err != nil || lease == nil || lease.MediaID != media.ID {
		t.Fatalf("acquire retryable media lease: %+v %v", lease, err)
	}
	deletedAt := time.Now().UTC()
	if _, err := r.mediaRepo.SoftDelete(ctx, 7, media.ID, deletedAt, deletedAt.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := r.mediaJobRepo.FailMediaLease(ctx, 7, lease.ID, lease.LeaseToken, "temporary decode failure", true); err != nil {
		t.Fatalf("pause deleted media lease: %v", err)
	}
	paused, err := r.mediaJobRepo.GetMediaLease(ctx, 7, lease.ID)
	if err != nil || paused == nil || paused.Status != biz.MediaJobStatusPausedDeleted || paused.Attempts != 1 || paused.LastError != "temporary decode failure" {
		t.Fatalf("expected retryable task to pause with history intact, got %+v err=%v", paused, err)
	}
	if _, err := r.mediaRepo.Restore(ctx, 7, media.ID); err != nil {
		t.Fatalf("restore media: %v", err)
	}
	if err := r.mediaJobRepo.ResumePausedForRestore(ctx, 7, media.ID, time.Now().UTC()); err != nil {
		t.Fatalf("resume paused job: %v", err)
	}
	resumed, err := r.mediaJobRepo.GetMediaLease(ctx, 7, lease.ID)
	if err != nil || resumed == nil || resumed.Status != biz.MediaJobStatusPending || resumed.Attempts != 1 || resumed.LastError != "temporary decode failure" {
		t.Fatalf("expected retryable task to resume without losing history, got %+v err=%v", resumed, err)
	}
	terminal, err := r.mediaJobRepo.GetMediaLease(ctx, 7, terminalJob.ID)
	if err != nil || terminal == nil || terminal.Status != biz.MediaJobStatusFailed || terminal.LastError != "invalid source" {
		t.Fatalf("terminal failure changed during restore: %+v err=%v", terminal, err)
	}
}

// Exercise repository SQL against the real migration schema, not AutoMigrate.
func newMigrationBackedMediaRepos(t *testing.T) *mediaTestRepos {
	t.Helper()
	r := newMediaTestRepos(t)
	if err := r.data.db.Migrator().DropTable(&MediaProcessingJob{}, &MediaUploadSession{}, &Media{}, &Event{}, &Plan{}, &AuthSession{}, &Account{}); err != nil {
		t.Fatal(err)
	}
	if err := r.data.db.Exec("DROP TABLE IF EXISTS schema_migrations").Error; err != nil {
		t.Fatal(err)
	}
	if err := migrations.Apply(context.Background(), r.data.db); err != nil {
		t.Fatal(err)
	}
	return r
}
