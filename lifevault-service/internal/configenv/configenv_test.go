package configenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lifevault-service/internal/conf"

	"google.golang.org/protobuf/types/known/durationpb"
)

func TestLoadLocalDoesNotOverrideExistingEnvironment(t *testing.T) {
	t.Setenv("DB_PASSWORD", "from-process")
	configDir := t.TempDir()
	envPath := filepath.Join(configDir, ".env")
	if err := os.WriteFile(envPath, []byte("DB_PASSWORD=from-file\nDB_NAME=from-file\n"), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	if err := LoadLocal(configDir); err != nil {
		t.Fatalf("LoadLocal() error = %v", err)
	}
	if got := os.Getenv("DB_PASSWORD"); got != "from-process" {
		t.Fatalf("DB_PASSWORD = %q, want process value", got)
	}
	if got := os.Getenv("DB_NAME"); got != "from-file" {
		t.Fatalf("DB_NAME = %q, want dotenv value", got)
	}
}

func TestLoadLocalAllowsMissingFile(t *testing.T) {
	if err := LoadLocal(t.TempDir()); err != nil {
		t.Fatalf("LoadLocal() error = %v, want nil", err)
	}
}

func TestValidateDatabaseReportsNamesWithoutValues(t *testing.T) {
	const sentinel = "must-not-appear-in-error"
	err := ValidateDatabase(&conf.Data{Database: &conf.Data_Database{
		Host:     sentinel,
		Port:     "3306",
		Username: "",
		Password: "",
		Database: "app_db",
	}})
	if err == nil {
		t.Fatal("ValidateDatabase() error = nil, want missing variable error")
	}
	message := err.Error()
	for _, name := range []string{"DB_USER", "DB_PASSWORD"} {
		if !strings.Contains(message, name) {
			t.Fatalf("error %q does not contain %s", message, name)
		}
	}
	if strings.Contains(message, sentinel) {
		t.Fatalf("error leaked configuration value: %q", message)
	}
}

func TestValidateDatabaseAcceptsCompleteConfig(t *testing.T) {
	err := ValidateDatabase(&conf.Data{Database: &conf.Data_Database{
		Host:     "mysql",
		Port:     "3306",
		Username: "app_user",
		Password: "secret",
		Database: "app_db",
	}})
	if err != nil {
		t.Fatalf("ValidateDatabase() error = %v, want nil", err)
	}
}

func TestValidateAuthRejectsWeakOrIncompleteConfigWithoutSecretLeak(t *testing.T) {
	const sentinel = "short-secret-should-not-leak"
	err := ValidateAuth(&conf.Auth{
		JwtSecret:  sentinel,
		AccessTtl:  durationpb.New(0),
		RefreshTtl: durationpb.New(-1),
	})
	if err == nil {
		t.Fatal("ValidateAuth() error = nil, want invalid auth config error")
	}
	message := err.Error()
	for _, want := range []string{"AUTH_JWT_SECRET", "AUTH_ACCESS_TTL", "AUTH_REFRESH_TTL"} {
		if !strings.Contains(message, want) {
			t.Fatalf("error %q does not contain %s", message, want)
		}
	}
	if strings.Contains(message, sentinel) {
		t.Fatalf("error leaked configuration value: %q", message)
	}
}

func TestValidateAuthRejectsWhitespaceOnlySecretWithoutSecretLeak(t *testing.T) {
	const sentinel = "                                "
	err := ValidateAuth(&conf.Auth{
		JwtSecret:  sentinel,
		AccessTtl:  durationpb.New(15 * time.Minute),
		RefreshTtl: durationpb.New(7 * 24 * time.Hour),
	})
	if err == nil {
		t.Fatal("ValidateAuth() error = nil, want invalid auth config error")
	}
	message := err.Error()
	if !strings.Contains(message, "AUTH_JWT_SECRET") {
		t.Fatalf("error %q does not contain AUTH_JWT_SECRET", message)
	}
	if strings.Contains(message, sentinel) {
		t.Fatalf("error leaked configuration value: %q", message)
	}
}

func TestValidateAuthAcceptsCompleteConfig(t *testing.T) {
	err := ValidateAuth(&conf.Auth{
		JwtSecret:  "0123456789abcdef0123456789abcdef",
		AccessTtl:  durationpb.New(15 * time.Minute),
		RefreshTtl: durationpb.New(7 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("ValidateAuth() error = %v, want nil", err)
	}
}

func TestValidateCOSRejectsMissingValuesWithoutSecretLeak(t *testing.T) {
	const sentinel = "cos-secret-should-not-leak"
	err := ValidateCOS(&conf.Storage{Cos: &conf.Storage_COS{
		SecretId:     sentinel,
		SecretKey:    "",
		Region:       "",
		Bucket:       "lifevault-1250000000",
		AppId:        "",
		ObjectPrefix: "",
		UploadTtl:    durationpb.New(15 * time.Minute),
		UrlTtl:       durationpb.New(5 * time.Minute),
	}})
	if err == nil {
		t.Fatal("ValidateCOS() error = nil, want invalid cos config error")
	}
	message := err.Error()
	for _, want := range []string{"COS_SECRET_KEY", "COS_REGION", "COS_APP_ID", "COS_OBJECT_PREFIX"} {
		if !strings.Contains(message, want) {
			t.Fatalf("error %q does not contain %s", message, want)
		}
	}
	if strings.Contains(message, sentinel) {
		t.Fatalf("error leaked configuration value: %q", message)
	}
}

func TestValidateCOSRejectsNilConfig(t *testing.T) {
	err := ValidateCOS(nil)
	if err == nil {
		t.Fatal("ValidateCOS() error = nil, want invalid cos config error")
	}
	message := err.Error()
	for _, want := range []string{
		"COS_SECRET_ID",
		"COS_SECRET_KEY",
		"COS_REGION",
		"COS_BUCKET",
		"COS_APP_ID",
		"COS_OBJECT_PREFIX",
		"COS_UPLOAD_TTL",
		"COS_URL_TTL",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("error %q does not contain %s", message, want)
		}
	}
}

func TestValidateCOSRejectsNonPositiveTTLs(t *testing.T) {
	err := ValidateCOS(&conf.Storage{Cos: &conf.Storage_COS{
		SecretId:     "secret-id",
		SecretKey:    "secret-key",
		Region:       "ap-guangzhou",
		Bucket:       "lifevault-1250000000",
		AppId:        "1250000000",
		ObjectPrefix: "lifevault/dev",
		UploadTtl:    durationpb.New(0),
		UrlTtl:       durationpb.New(-1 * time.Second),
	}})
	if err == nil {
		t.Fatal("ValidateCOS() error = nil, want invalid ttl error")
	}
	message := err.Error()
	for _, want := range []string{"COS_UPLOAD_TTL", "COS_URL_TTL"} {
		if !strings.Contains(message, want) {
			t.Fatalf("error %q does not contain %s", message, want)
		}
	}
}

func TestValidateCOSRejectsUnsafeObjectPrefix(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
	}{
		{name: "empty", prefix: ""},
		{name: "control char", prefix: "lifevault/dev\x00"},
		{name: "traversal", prefix: "lifevault/../dev"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateCOS(&conf.Storage{Cos: &conf.Storage_COS{
				SecretId:     "secret-id",
				SecretKey:    "secret-key",
				Region:       "ap-guangzhou",
				Bucket:       "lifevault-1250000000",
				AppId:        "1250000000",
				ObjectPrefix: tc.prefix,
				UploadTtl:    durationpb.New(15 * time.Minute),
				UrlTtl:       durationpb.New(5 * time.Minute),
			}})
			if err == nil {
				t.Fatal("ValidateCOS() error = nil, want invalid prefix error")
			}
			message := err.Error()
			if !strings.Contains(message, "COS_OBJECT_PREFIX") {
				t.Fatalf("error %q does not contain COS_OBJECT_PREFIX", message)
			}
			if tc.prefix != "" && strings.Contains(message, tc.prefix) {
				t.Fatalf("error leaked configuration value: %q", message)
			}
		})
	}
}

func TestValidateCOSAcceptsCompleteConfigWithoutRoleArn(t *testing.T) {
	err := ValidateCOS(&conf.Storage{Cos: &conf.Storage_COS{
		SecretId:     "secret-id",
		SecretKey:    "secret-key",
		Region:       "ap-guangzhou",
		Bucket:       "lifevault-1250000000",
		AppId:        "1250000000",
		ObjectPrefix: "lifevault/dev",
		UploadTtl:    durationpb.New(15 * time.Minute),
		UrlTtl:       durationpb.New(5 * time.Minute),
	}})
	if err != nil {
		t.Fatalf("ValidateCOS() error = %v, want nil", err)
	}
}
