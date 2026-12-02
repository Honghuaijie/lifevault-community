package storage

import (
	"context"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxObjectComponentLength = 96
	defaultReadableName      = "file"
)

// ObjectStorage 抽象对象存储能力，业务层只感知对象 Key 和授权结果。
type ObjectStorage interface {
	IssueUploadGrant(ctx context.Context, objectKey string, sizeBytes int64, mimeType string, ttl time.Duration) (*UploadGrant, error)
	HeadObject(ctx context.Context, objectKey string) (*ObjectInfo, error)
	GetObject(ctx context.Context, objectKey string) (io.ReadCloser, *ObjectInfo, error)
	PutObject(ctx context.Context, objectKey string, body io.Reader, sizeBytes int64, mimeType string) (*ObjectInfo, error)
	PresignGet(ctx context.Context, objectKey string, ttl time.Duration) (*PresignedURL, error)
	DeleteObject(ctx context.Context, objectKey string) error
}

// UploadGrant 描述后端签发给前端的单对象临时上传授权。
type UploadGrant struct {
	TemporarySecretID  string
	TemporarySecretKey string
	SessionToken       string
	ExpiredAt          time.Time
	Region             string
	Bucket             string
	ObjectKey          string
}

// ObjectInfo 描述对象存储中的对象元数据。
type ObjectInfo struct {
	RequestID    string
	ObjectKey    string
	SizeBytes    int64
	ContentType  string
	ETag         string
	LastModified time.Time
	Metadata     map[string]string
}

// PresignedURL 描述后端生成的短期访问地址。
type PresignedURL struct {
	URL       string
	ExpiredAt time.Time
	ObjectKey string
}

// BuildObjectKey 生成固定归属路径的对象 Key；输入非法时返回空字符串。
func BuildObjectKey(prefix string, ownerID, eventID uint64, uploadID, safeName string) string {
	normalizedPrefix := trimSlashes(strings.TrimSpace(prefix))
	if normalizedPrefix == "" {
		return ""
	}
	if containsRejectedChars(normalizedPrefix) || strings.Contains(normalizedPrefix, "..") {
		return ""
	}
	normalizedUploadID := normalizeObjectComponent(uploadID, false)
	if normalizedUploadID == "" {
		return ""
	}
	normalizedName := normalizeObjectComponent(safeName, true)
	if normalizedName == "" {
		return ""
	}
	return strings.Join([]string{
		normalizedPrefix,
		"accounts",
		strconv.FormatUint(ownerID, 10),
		"events",
		strconv.FormatUint(eventID, 10),
		normalizedUploadID,
		"original",
		normalizedName,
	}, "/")
}

func normalizeObjectComponent(value string, allowReadableFallback bool) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > maxObjectComponentLength {
		return ""
	}
	if containsRejectedChars(trimmed) || strings.Contains(trimmed, "..") || strings.Contains(trimmed, "/") || strings.Contains(trimmed, "\\") {
		return ""
	}
	var builder strings.Builder
	lastDash := false
	for _, r := range trimmed {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			builder.WriteRune(unicode.ToLower(r))
			lastDash = false
		case r == '.', r == '-', r == '_':
			builder.WriteRune(r)
			lastDash = false
		case unicode.IsSpace(r):
			if !lastDash {
				builder.WriteRune('-')
				lastDash = true
			}
		default:
			if !lastDash {
				builder.WriteRune('-')
				lastDash = true
			}
		}
	}
	normalized := strings.Trim(builder.String(), "-._")
	if normalized == "" && allowReadableFallback {
		return defaultReadableName
	}
	return normalized
}

func trimSlashes(value string) string {
	return strings.Trim(value, "/")
}

func containsRejectedChars(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// DerivativeStorage is required by v2 workers; user upload grants cannot write these keys.
type DerivativeStorage interface {
	ObjectStorage
	PutDerivative(context.Context, string, io.Reader, int64, map[string]string) (*ObjectInfo, error)
}
