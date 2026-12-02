package data

import (
	"reflect"
	"strings"
	"testing"
)

func TestMediaModelContracts(t *testing.T) {
	if got := (MediaUploadSession{}).TableName(); got != "media_upload_sessions" {
		t.Fatalf("unexpected media upload session table name: %q", got)
	}
	if got := (Media{}).TableName(); got != "media" {
		t.Fatalf("unexpected media table name: %q", got)
	}
	if got := (MediaProcessingJob{}).TableName(); got != "media_processing_jobs" {
		t.Fatalf("unexpected media processing job table name: %q", got)
	}

	assertStructTagContains(t, Media{}, "ProcessingStatus", "index:idx_media_processing_status")
	assertStructTagContains(t, Media{}, "PurgeAt", "index:idx_media_purge_at")
	assertStructTagContains(t, Media{}, "EventID", "uniqueIndex:idx_media_event_fingerprint")
	assertStructTagContains(t, Media{}, "Fingerprint", "uniqueIndex:idx_media_event_fingerprint")
	assertStructTagContains(t, MediaUploadSession{}, "Status", "index:idx_media_upload_sessions_owner_event_status_expires")
	assertStructTagContains(t, MediaProcessingJob{}, "MediaID", "uniqueIndex:idx_media_processing_jobs_media_job_type")
}

func assertStructTagContains(t *testing.T, model any, fieldName string, want string) {
	t.Helper()

	typ := reflect.TypeOf(model)
	field, ok := typ.FieldByName(fieldName)
	if !ok {
		t.Fatalf("missing field %s on %s", fieldName, typ.Name())
	}
	if !strings.Contains(string(field.Tag), want) {
		t.Fatalf("expected %s.%s tag to contain %q, got %q", typ.Name(), fieldName, want, string(field.Tag))
	}
}
