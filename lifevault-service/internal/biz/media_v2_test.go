package biz

import (
	"context"
	"lifevault-service/internal/auth"
	"testing"
)

func TestV2UploadCreatesOneJobWithoutResettingFailures(t *testing.T) {
	jobs := &mediaJobRepoFake{}
	uc := &MediaUsecase{jobs: jobs}
	if err := uc.createProcessingJobs(context.Background(), 7, &Media{ID: 1, MediaType: MediaTypeVideo}); err != nil {
		t.Fatal(err)
	}
	if len(jobs.created) != 1 || jobs.created[0].JobType != "media_process_v2" || len(jobs.resets) != 0 {
		t.Fatalf("jobs=%+v resets=%+v", jobs.created, jobs.resets)
	}
}
func TestV2RejectsUserRetryWithoutDependencies(t *testing.T) {
	uc := &MediaUsecase{}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("retry touched dependencies: %v", r)
		}
	}()
	if _, err := uc.RetryProcessing(auth.WithAccountID(context.Background(), 7), 1); err == nil {
		t.Fatal("retry must be disabled")
	}
}
func TestV2OnlyOriginalAvailableWhenCoverFailed(t *testing.T) {
	media := &Media{MediaType: "image", UploadStatus: "confirmed", ProcessingStatus: "failed", OriginalKey: "original", ThumbnailKey: "stale"}
	if key, err := mediaObjectKeyForUsage(media, "original"); err != nil || key != "original" {
		t.Fatalf("original: %s %v", key, err)
	}
	if _, err := mediaObjectKeyForUsage(media, "thumbnail"); err == nil {
		t.Fatal("failed cover signed")
	}
	if _, err := mediaObjectKeyForUsage(media, "preview"); err == nil {
		t.Fatal("preview accepted")
	}
}
