package biz

import (
	"context"
	"strings"
	"testing"
	"time"

	"lifevault-service/internal/auth"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/storage"
)

func TestPrepareUploadResumesSameObjectAndDetectsLostCompletion(t *testing.T) {
	for _, uploaded := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial", true: "completed"}[uploaded], func(t *testing.T) {
			session := &MediaUploadSession{ID: "resume", OwnerID: 7, EventID: 33, OriginalName: "a.jpg", MimeType: "image/jpeg", SizeBytes: 10, Fingerprint: strings.Repeat("a", 64), ObjectKey: "original-key", Status: MediaUploadSessionStatusIssued, ExpiresAt: time.Now().Add(24 * time.Hour)}
			sessions := &mediaUploadSessionRepoFake{getByIDFn: func(_ context.Context, owner int32, id string) (*MediaUploadSession, error) {
				if owner != 7 || id != "resume" {
					t.Fatal("wrong session scope")
				}
				return session, nil
			}}
			backend := &mediaStorageFake{headFn: func(context.Context, string) (*storage.ObjectInfo, error) {
				if uploaded {
					return &storage.ObjectInfo{SizeBytes: 10, ContentType: "image/jpeg"}, nil
				}
				return nil, nil
			}}
			uc := newMediaUsecaseForTest(t, mediaEventRepoFake{getFn: func(context.Context, int32, int32) (*Event, error) { return &Event{ID: 33}, nil }}, sessions, &mediaRepoFake{}, &mediaJobRepoFake{}, backend)
			result, err := uc.PrepareUpload(auth.WithAccountID(context.Background(), 7), &PrepareUploadInput{UploadID: "resume", EventID: 33, OriginalName: "a.jpg", MimeType: "image/jpeg", SizeBytes: 10, Fingerprint: strings.Repeat("a", 64)})
			if err != nil {
				t.Fatal(err)
			}
			if result.UploadId != "resume" || result.ObjectKey != "original-key" || result.Uploaded != uploaded || len(sessions.created) != 0 {
				t.Fatalf("not resumed: %+v", result)
			}
		})
	}
}

func TestPrepareUploadRejectsMismatchedResume(t *testing.T) {
	for name, mutate := range map[string]func(*MediaUploadSession){
		"owner":            func(s *MediaUploadSession) { s.OwnerID = 8 },
		"event":            func(s *MediaUploadSession) { s.EventID = 34 },
		"name":             func(s *MediaUploadSession) { s.OriginalName = "b.jpg" },
		"mime":             func(s *MediaUploadSession) { s.MimeType = "video/mp4" },
		"size":             func(s *MediaUploadSession) { s.SizeBytes = 11 },
		"fingerprint":      func(s *MediaUploadSession) { s.Fingerprint = strings.Repeat("b", 64) },
		"expired":          func(s *MediaUploadSession) { s.Status = MediaUploadSessionStatusExpired },
		"cancelled":        func(s *MediaUploadSession) { s.Status = MediaUploadSessionStatusCancelled },
		"cleanup imminent": func(s *MediaUploadSession) { s.ExpiresAt = time.Now().Add(time.Minute) },
	} {
		t.Run(name, func(t *testing.T) {
			session := &MediaUploadSession{ID: "resume", OwnerID: 7, EventID: 33, OriginalName: "a.jpg", MimeType: "image/jpeg", SizeBytes: 10, Fingerprint: strings.Repeat("a", 64), Status: MediaUploadSessionStatusIssued, ExpiresAt: time.Now().Add(time.Hour)}
			mutate(session)
			backend := &mediaStorageFake{}
			uc := newMediaUsecaseForTest(t, mediaEventRepoFake{getFn: func(context.Context, int32, int32) (*Event, error) { return &Event{ID: 33}, nil }}, &mediaUploadSessionRepoFake{getByIDFn: func(context.Context, int32, string) (*MediaUploadSession, error) { return session, nil }}, &mediaRepoFake{}, &mediaJobRepoFake{}, backend)
			_, err := uc.PrepareUpload(auth.WithAccountID(context.Background(), 7), &PrepareUploadInput{UploadID: "resume", EventID: 33, OriginalName: "a.jpg", MimeType: "image/jpeg", SizeBytes: 10, Fingerprint: strings.Repeat("a", 64)})
			if err == nil || len(backend.issued) != 0 {
				t.Fatal("mismatched session must not receive credentials")
			}
		})
	}
}

func TestConfirmExpiredSessionReturnsRecoverableConflict(t *testing.T) {
	for _, state := range []string{MediaUploadSessionStatusExpired, MediaUploadSessionStatusCancelled} {
		uc := newMediaUsecaseForTest(t, mediaEventRepoFake{}, &mediaUploadSessionRepoFake{getByIDFn: func(context.Context, int32, string) (*MediaUploadSession, error) {
			return &MediaUploadSession{ID: "old", Status: state}, nil
		}}, &mediaRepoFake{}, &mediaJobRepoFake{}, &mediaStorageFake{})
		_, err := uc.ConfirmUpload(auth.WithAccountID(context.Background(), 7), &ConfirmUploadInput{UploadID: "old"})
		if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrConflict.Code {
			t.Fatalf("expired session must be recoverable, got %v", err)
		}
	}
}
