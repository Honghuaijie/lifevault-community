package configenv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"lifevault-service/internal/conf"

	"github.com/joho/godotenv"
)

// LoadLocal loads optional local variables without overriding values already
// supplied by the operating system or container runtime.
func LoadLocal(basePath string) error {
	err := godotenv.Load(filepath.Join(basePath, ".env"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ValidateDatabase reports missing environment-backed database fields without
// including any configuration values in the error.
func ValidateDatabase(data *conf.Data) error {
	missing := make([]string, 0, 5)
	if data == nil || data.Database == nil {
		missing = append(missing, "DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME")
	} else {
		database := data.Database
		fields := []struct {
			name  string
			value string
		}{
			{name: "DB_HOST", value: database.Host},
			{name: "DB_PORT", value: database.Port},
			{name: "DB_USER", value: database.Username},
			{name: "DB_PASSWORD", value: database.Password},
			{name: "DB_NAME", value: database.Database},
		}
		for _, field := range fields {
			if strings.TrimSpace(field.value) == "" {
				missing = append(missing, field.name)
			}
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return nil
}

// ValidateAuth reports invalid auth configuration without including secrets in
// the error message.
func ValidateAuth(auth *conf.Auth) error {
	invalid := make([]string, 0, 3)
	secret := ""
	if auth != nil {
		secret = strings.TrimSpace(auth.JwtSecret)
	}
	if len(secret) < 32 {
		invalid = append(invalid, "AUTH_JWT_SECRET")
	}
	if auth == nil || auth.AccessTtl == nil || auth.AccessTtl.AsDuration() <= 0 {
		invalid = append(invalid, "AUTH_ACCESS_TTL")
	}
	if auth == nil || auth.RefreshTtl == nil || auth.RefreshTtl.AsDuration() <= 0 {
		invalid = append(invalid, "AUTH_REFRESH_TTL")
	}
	if len(invalid) > 0 {
		return fmt.Errorf("invalid auth environment variables: %s", strings.Join(invalid, ", "))
	}
	return nil
}

// ValidateCOS reports invalid COS configuration without including secret
// values in the error message.
func ValidateCOS(storage *conf.Storage) error {
	invalid := make([]string, 0, 8)
	cos := (*conf.Storage_COS)(nil)
	if storage != nil {
		cos = storage.Cos
	}
	fields := []struct {
		name  string
		value string
	}{
		{name: "COS_SECRET_ID", value: ""},
		{name: "COS_SECRET_KEY", value: ""},
		{name: "COS_REGION", value: ""},
		{name: "COS_BUCKET", value: ""},
		{name: "COS_APP_ID", value: ""},
		{name: "COS_OBJECT_PREFIX", value: ""},
	}
	if cos != nil {
		fields[0].value = cos.SecretId
		fields[1].value = cos.SecretKey
		fields[2].value = cos.Region
		fields[3].value = cos.Bucket
		fields[4].value = cos.AppId
		fields[5].value = cos.ObjectPrefix
	}
	for _, field := range fields {
		if field.name == "COS_OBJECT_PREFIX" {
			if !isValidObjectPrefix(field.value) {
				invalid = append(invalid, field.name)
			}
			continue
		}
		if strings.TrimSpace(field.value) == "" {
			invalid = append(invalid, field.name)
		}
	}
	if cos == nil || cos.UploadTtl == nil || cos.UploadTtl.AsDuration() <= 0 {
		invalid = append(invalid, "COS_UPLOAD_TTL")
	}
	if cos == nil || cos.UrlTtl == nil || cos.UrlTtl.AsDuration() <= 0 {
		invalid = append(invalid, "COS_URL_TTL")
	}
	if len(invalid) > 0 {
		return fmt.Errorf("invalid cos environment variables: %s", strings.Join(invalid, ", "))
	}
	return nil
}

func isValidObjectPrefix(prefix string) bool {
	trimmed := strings.TrimSpace(prefix)
	if trimmed == "" {
		return false
	}
	normalized := strings.Trim(trimmed, "/")
	if normalized == "" {
		return false
	}
	if strings.Contains(normalized, "..") || strings.Contains(normalized, "\\") {
		return false
	}
	for _, r := range normalized {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
