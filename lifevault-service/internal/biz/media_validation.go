package biz

import (
	"encoding/hex"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	httpErrors "lifevault-service/internal/errors"
)

const (
	MediaMaxImageSizeBytes    int64 = 50 * 1024 * 1024
	MediaMaxVideoSizeBytes    int64 = 500 * 1024 * 1024
	MediaOriginalNameMaxRunes       = 255
	mediaDefaultDisplayName         = "file"
)

var (
	validMediaUploadSessionStatuses = map[string]struct{}{
		MediaUploadSessionStatusIssued:    {},
		MediaUploadSessionStatusConfirmed: {},
		MediaUploadSessionStatusExpired:   {},
		MediaUploadSessionStatusCancelled: {},
	}
	validMediaProcessingStatuses = map[string]struct{}{
		MediaProcessingStatusPending:    {},
		MediaProcessingStatusProcessing: {},
		MediaProcessingStatusReady:      {},
		MediaProcessingStatusFailed:     {},
	}
	mediaSpecsByMime = map[string]mediaInputSpec{
		"image/jpeg": {
			mediaType: MediaTypeImage,
			maxSize:   MediaMaxImageSizeBytes,
			allowedExts: map[string]struct{}{
				".jpg":  {},
				".jpeg": {},
			},
		},
		"image/png": {
			mediaType: MediaTypeImage,
			maxSize:   MediaMaxImageSizeBytes,
			allowedExts: map[string]struct{}{
				".png": {},
			},
		},
		"image/webp": {
			mediaType: MediaTypeImage,
			maxSize:   MediaMaxImageSizeBytes,
			allowedExts: map[string]struct{}{
				".webp": {},
			},
		},
		"image/heic": {
			mediaType: MediaTypeImage,
			maxSize:   MediaMaxImageSizeBytes,
			allowedExts: map[string]struct{}{
				".heic": {},
			},
		},
		"image/heif": {
			mediaType: MediaTypeImage,
			maxSize:   MediaMaxImageSizeBytes,
			allowedExts: map[string]struct{}{
				".heic": {},
				".heif": {},
			},
		},
		"video/mp4": {
			mediaType: MediaTypeVideo,
			maxSize:   MediaMaxVideoSizeBytes,
			allowedExts: map[string]struct{}{
				".mp4": {},
			},
		},
		"video/quicktime": {
			mediaType: MediaTypeVideo,
			maxSize:   MediaMaxVideoSizeBytes,
			allowedExts: map[string]struct{}{
				".mov": {},
			},
		},
	}
)

type mediaInputSpec struct {
	mediaType   string
	maxSize     int64
	allowedExts map[string]struct{}
}

func IsValidMediaUploadSessionStatus(status string) bool {
	_, ok := validMediaUploadSessionStatuses[status]
	return ok
}

func IsValidMediaProcessingStatus(status string) bool {
	_, ok := validMediaProcessingStatuses[status]
	return ok
}

func NormalizeMediaFingerprint(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) != 64 {
		return "", invalidMediaError()
	}
	lowered := strings.ToLower(trimmed)
	if _, err := hex.DecodeString(lowered); err != nil {
		return "", invalidMediaError()
	}
	return lowered, nil
}

func ValidateMediaInput(name, mime string, size int64, fingerprint string) (string, string, string, error) {
	spec, ext, err := classifyMediaInput(name, mime, size, fingerprint)
	if err != nil {
		return "", "", "", err
	}
	return spec.mediaType, ext, buildSafeMediaDisplayName(name, ext), nil
}

func classifyMediaInput(name, mime string, size int64, fingerprint string) (mediaInputSpec, string, error) {
	if size <= 0 {
		return mediaInputSpec{}, "", invalidMediaError()
	}
	spec, ok := mediaSpecsByMime[strings.ToLower(strings.TrimSpace(mime))]
	if !ok {
		return mediaInputSpec{}, "", invalidMediaError()
	}
	_, ext, err := validateMediaName(name)
	if err != nil {
		return mediaInputSpec{}, "", err
	}
	if _, ok := spec.allowedExts[ext]; !ok {
		return mediaInputSpec{}, "", invalidMediaError()
	}
	if size > spec.maxSize {
		return mediaInputSpec{}, "", invalidMediaError()
	}
	if _, err := NormalizeMediaFingerprint(fingerprint); err != nil {
		return mediaInputSpec{}, "", err
	}
	return spec, ext, nil
}

func validateMediaName(name string) (string, string, error) {
	if strings.TrimSpace(name) == "" {
		return "", "", invalidMediaError()
	}
	if utf8.RuneCountInString(name) > MediaOriginalNameMaxRunes {
		return "", "", invalidMediaError()
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return "", "", invalidMediaError()
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", "", invalidMediaError()
		}
	}
	ext := strings.ToLower(path.Ext(name))
	if ext == "" {
		return "", "", invalidMediaError()
	}
	stem := strings.TrimSuffix(name, path.Ext(name))
	if stem == "" {
		stem = mediaDefaultDisplayName
	}
	return stem, ext, nil
}

func buildSafeMediaDisplayName(name, ext string) string {
	stem := strings.TrimSuffix(name, path.Ext(name))
	if stem == "" {
		stem = mediaDefaultDisplayName
	}
	return stem + ext
}

func invalidMediaError() error {
	return httpErrors.E(httpErrors.ErrInvalidMedia)
}
