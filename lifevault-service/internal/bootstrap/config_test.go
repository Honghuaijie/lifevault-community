package bootstrap

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadResolvesProcessEnvironment(t *testing.T) {
	t.Setenv("DB_PASSWORD", "from-process")

	configDir := t.TempDir()
	content := []byte("data:\n  database:\n    password: \"${DB_PASSWORD}\"\n")
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), content, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	bootstrap, cleanup, err := Load(configDir, "")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	defer cleanup()

	if got := bootstrap.Data.Database.Password; got != "from-process" {
		t.Fatalf("database password = %q, want process environment value", got)
	}
}

func TestLoadReadsLocalDotEnvWithoutOverridingProcessEnv(t *testing.T) {
	t.Setenv("DB_HOST", "from-process")

	configDir := t.TempDir()
	configContent := []byte("data:\n  database:\n    host: \"${DB_HOST}\"\n")
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), configContent, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, ".env"), []byte("DB_HOST=from-dotenv\n"), 0o600); err != nil {
		t.Fatalf("write dotenv: %v", err)
	}

	bootstrap, cleanup, err := Load(configDir, "")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	defer cleanup()

	if got := bootstrap.Data.Database.Host; got != "from-process" {
		t.Fatalf("database host = %q, want process environment value", got)
	}
}

func TestLoadNormalizesHumanReadableDurationEnvironmentValues(t *testing.T) {
	t.Setenv("AUTH_ACCESS_TTL", "15m")
	t.Setenv("AUTH_REFRESH_TTL", "168h")
	t.Setenv("COS_UPLOAD_TTL", "15m")
	t.Setenv("COS_URL_TTL", "5m")

	configDir := t.TempDir()
	configContent := []byte(`auth:
  access_ttl: "${AUTH_ACCESS_TTL}"
  refresh_ttl: "${AUTH_REFRESH_TTL}"
storage:
  cos:
    upload_ttl: "${COS_UPLOAD_TTL}"
    url_ttl: "${COS_URL_TTL}"
`)
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), configContent, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	bootstrapConfig, cleanup, err := Load(configDir, "")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	defer cleanup()

	if got := bootstrapConfig.Auth.AccessTtl.AsDuration(); got != 15*time.Minute {
		t.Fatalf("access ttl = %s, want 15m", got)
	}
	if got := bootstrapConfig.Auth.RefreshTtl.AsDuration(); got != 168*time.Hour {
		t.Fatalf("refresh ttl = %s, want 168h", got)
	}
	if got := bootstrapConfig.Storage.Cos.UploadTtl.AsDuration(); got != 15*time.Minute {
		t.Fatalf("upload ttl = %s, want 15m", got)
	}
	if got := bootstrapConfig.Storage.Cos.UrlTtl.AsDuration(); got != 5*time.Minute {
		t.Fatalf("url ttl = %s, want 5m", got)
	}
}

func TestBundledProductionConfigAcceptsDatabaseDurationDefaults(t *testing.T) {
	for _, name := range []string{
		"DB_CONN_MAX_LIFETIME", "DB_CONN_MAX_IDLE_TIME", "DB_CONNECT_TIMEOUT", "DB_READ_TIMEOUT", "DB_WRITE_TIMEOUT",
	} {
		value, wasSet := os.LookupEnv(name)
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if wasSet {
				_ = os.Setenv(name, value)
			} else {
				_ = os.Unsetenv(name)
			}
		})
	}

	bootstrapConfig, cleanup, err := Load(filepath.Join("..", "..", "configs"), "prod")
	if err != nil {
		t.Fatalf("load bundled production config: %v", err)
	}
	defer cleanup()
	if got := bootstrapConfig.Data.Database.ConnMaxLifetime.AsDuration(); got != 30*time.Minute {
		t.Fatalf("connection max lifetime = %s, want 30m", got)
	}
	if got := bootstrapConfig.Data.Database.ConnMaxIdleTime.AsDuration(); got != 5*time.Minute {
		t.Fatalf("connection max idle time = %s, want 5m", got)
	}
}

func TestLoadNormalizesDatabaseDurationEnvironmentValues(t *testing.T) {
	t.Setenv("DB_CONN_MAX_LIFETIME", "30m")
	t.Setenv("DB_CONN_MAX_IDLE_TIME", "5m")
	configDir := t.TempDir()
	content := []byte("data:\n  database:\n    conn_max_lifetime: \"${DB_CONN_MAX_LIFETIME}\"\n    conn_max_idle_time: \"${DB_CONN_MAX_IDLE_TIME}\"\n")
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	bootstrapConfig, cleanup, err := Load(configDir, "")
	if err != nil {
		t.Fatalf("load human-readable database durations: %v", err)
	}
	defer cleanup()
	if got := bootstrapConfig.Data.Database.ConnMaxLifetime.AsDuration(); got != 30*time.Minute {
		t.Fatalf("connection max lifetime = %s, want 30m", got)
	}
	if got := bootstrapConfig.Data.Database.ConnMaxIdleTime.AsDuration(); got != 5*time.Minute {
		t.Fatalf("connection max idle time = %s, want 5m", got)
	}
}

func TestLoadConvertsBooleanEnvironmentValues(t *testing.T) {
	t.Setenv("AUTH_COOKIE_SECURE", "false")

	configDir := t.TempDir()
	configContent := []byte("auth:\n  cookie_secure: ${AUTH_COOKIE_SECURE}\n")
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), configContent, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	bootstrapConfig, cleanup, err := Load(configDir, "")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	defer cleanup()

	if bootstrapConfig.Auth.GetCookieSecure() {
		t.Fatal("cookie secure = true, want false")
	}
}

func TestLoadPreservesNumericStringEnvironmentValues(t *testing.T) {
	t.Setenv("DB_PORT", "13306")
	t.Setenv("COS_APP_ID", "123456")

	configDir := t.TempDir()
	configContent := []byte(`data:
  database:
    port: "${DB_PORT}"
storage:
  cos:
    app_id: "${COS_APP_ID}"
`)
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), configContent, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	bootstrapConfig, cleanup, err := Load(configDir, "")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	defer cleanup()

	if got := bootstrapConfig.Data.Database.Port; got != "13306" {
		t.Fatalf("database port = %q, want numeric string 13306", got)
	}
	if got := bootstrapConfig.Storage.Cos.AppId; got != "123456" {
		t.Fatalf("cos app id = %q, want numeric string 123456", got)
	}
}
