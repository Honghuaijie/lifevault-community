package biz

import (
	"strings"
	"testing"

	httpErrors "lifevault-service/internal/errors"
)

func TestValidateMediaInputAcceptsSupportedImageFormats(t *testing.T) {
	cases := []struct {
		name      string
		mime      string
		inputName string
		wantType  string
		wantExt   string
		wantSafe  string
		maxSize   int64
	}{
		{name: "jpeg", mime: "image/jpeg", inputName: "holiday.JPG", wantType: MediaTypeImage, wantExt: ".jpg", wantSafe: "holiday.jpg", maxSize: MediaMaxImageSizeBytes},
		{name: "png", mime: "image/png", inputName: "cover.png", wantType: MediaTypeImage, wantExt: ".png", wantSafe: "cover.png", maxSize: MediaMaxImageSizeBytes},
		{name: "webp", mime: "image/webp", inputName: "thumb.WEBP", wantType: MediaTypeImage, wantExt: ".webp", wantSafe: "thumb.webp", maxSize: MediaMaxImageSizeBytes},
		{name: "heic", mime: "image/heic", inputName: "portrait.HEIC", wantType: MediaTypeImage, wantExt: ".heic", wantSafe: "portrait.heic", maxSize: MediaMaxImageSizeBytes},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotExt, gotSafe, err := ValidateMediaInput(tc.inputName, tc.mime, tc.maxSize, strings.Repeat("a", 64))
			if err != nil {
				t.Fatalf("validate media input: %v", err)
			}
			if gotType != tc.wantType || gotExt != tc.wantExt || gotSafe != tc.wantSafe {
				t.Fatalf("unexpected validation result: type=%q ext=%q safe=%q", gotType, gotExt, gotSafe)
			}
		})
	}
}

func TestValidateMediaInputAcceptsSupportedVideoFormats(t *testing.T) {
	cases := []struct {
		name      string
		mime      string
		inputName string
		wantExt   string
	}{
		{name: "mp4", mime: "video/mp4", inputName: "clip.MP4", wantExt: ".mp4"},
		{name: "mov", mime: "video/quicktime", inputName: "clip.MOV", wantExt: ".mov"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotExt, gotSafe, err := ValidateMediaInput(tc.inputName, tc.mime, MediaMaxVideoSizeBytes, strings.Repeat("b", 64))
			if err != nil {
				t.Fatalf("validate media input: %v", err)
			}
			wantSafe := strings.TrimSuffix(tc.inputName, strings.ToUpper(tc.wantExt)) + tc.wantExt
			if gotType != MediaTypeVideo || gotExt != tc.wantExt || gotSafe != wantSafe {
				t.Fatalf("unexpected validation result: type=%q ext=%q safe=%q", gotType, gotExt, gotSafe)
			}
		})
	}
}

func TestValidateMediaInputRejectsOversizeAndMismatchedTypes(t *testing.T) {
	tooLargeImage := MediaMaxImageSizeBytes + 1
	tooLargeVideo := MediaMaxVideoSizeBytes + 1

	cases := []struct {
		name      string
		inputName string
		mime      string
		size      int64
		sha       string
	}{
		{name: "image too large", inputName: "photo.jpg", mime: "image/jpeg", size: tooLargeImage, sha: strings.Repeat("c", 64)},
		{name: "video too large", inputName: "movie.mp4", mime: "video/mp4", size: tooLargeVideo, sha: strings.Repeat("d", 64)},
		{name: "mime mismatch", inputName: "photo.png", mime: "image/jpeg", size: MediaMaxImageSizeBytes, sha: strings.Repeat("e", 64)},
		{name: "unknown mime", inputName: "photo.gif", mime: "image/gif", size: MediaMaxImageSizeBytes, sha: strings.Repeat("f", 64)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := ValidateMediaInput(tc.inputName, tc.mime, tc.size, tc.sha)
			if err == nil {
				t.Fatalf("expected validation error for %+v", tc)
			}
			if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidMedia.Code {
				t.Fatalf("expected media validation error, got %#v", got)
			}
		})
	}
}

func TestValidateMediaInputRejectsInvalidShaAndName(t *testing.T) {
	longName := strings.Repeat("界", MediaOriginalNameMaxRunes+1) + ".jpg"

	cases := []struct {
		name      string
		inputName string
		mime      string
		sha       string
	}{
		{name: "sha too short", inputName: "photo.jpg", mime: "image/jpeg", sha: "abcd"},
		{name: "sha not hex", inputName: "photo.jpg", mime: "image/jpeg", sha: strings.Repeat("g", 64)},
		{name: "path separator", inputName: "../escape.jpg", mime: "image/jpeg", sha: strings.Repeat("1", 64)},
		{name: "control char", inputName: "bad\x00name.jpg", mime: "image/jpeg", sha: strings.Repeat("2", 64)},
		{name: "unicode too long", inputName: longName, mime: "image/jpeg", sha: strings.Repeat("3", 64)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := ValidateMediaInput(tc.inputName, tc.mime, MediaMaxImageSizeBytes, tc.sha)
			if err == nil {
				t.Fatalf("expected validation error for %+v", tc)
			}
			if got := httpErrors.FromError(err); got == nil || got.Code != httpErrors.ErrInvalidMedia.Code {
				t.Fatalf("expected media validation error, got %#v", got)
			}
		})
	}
}

func TestNormalizeMediaFingerprintLowercasesValidDigest(t *testing.T) {
  got, err := NormalizeMediaFingerprint(strings.Repeat("A", 64))
  if err != nil {
    t.Fatalf("normalize fingerprint: %v", err)
  }
  if want := strings.Repeat("a", 64); got != want {
    t.Fatalf("fingerprint=%q want=%q", got, want)
  }
}

func TestMediaStatusRules(t *testing.T) {
	for _, status := range []string{
		MediaUploadSessionStatusIssued,
		MediaUploadSessionStatusConfirmed,
		MediaUploadSessionStatusExpired,
		MediaUploadSessionStatusCancelled,
	} {
		if !IsValidMediaUploadSessionStatus(status) {
			t.Fatalf("expected upload session status %q to be valid", status)
		}
	}

	for _, status := range []string{
		MediaProcessingStatusPending,
		MediaProcessingStatusProcessing,
		MediaProcessingStatusReady,
		MediaProcessingStatusFailed,
	} {
		if !IsValidMediaProcessingStatus(status) {
			t.Fatalf("expected processing status %q to be valid", status)
		}
	}

	if IsValidMediaUploadSessionStatus("nope") || IsValidMediaProcessingStatus("nope") {
		t.Fatal("expected unknown statuses to be invalid")
	}
}
