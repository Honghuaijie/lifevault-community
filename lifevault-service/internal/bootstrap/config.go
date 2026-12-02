package bootstrap

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lifevault-service/internal/conf"
	"lifevault-service/internal/configenv"

	"github.com/go-kratos/kratos/v2/config"
	envconfig "github.com/go-kratos/kratos/v2/config/env"
	"github.com/go-kratos/kratos/v2/config/file"
)

func Load(basePath, env string) (*conf.Bootstrap, func(), error) {
	if err := configenv.LoadLocal(basePath); err != nil {
		return nil, nil, err
	}
	normalizeDurationEnvironment()

	sources := []config.Source{
		file.NewSource(filepath.Join(basePath, "config.yaml")),
	}
	if env != "" {
		sources = append(sources, file.NewSource(filepath.Join(basePath, fmt.Sprintf("config-%s.yaml", env))))
	}
	sources = append(sources, envconfig.NewSource())

	cfg := config.New(config.WithSource(sources...), config.WithResolver(resolveEnvironmentValues))
	if err := cfg.Load(); err != nil {
		return nil, nil, err
	}

	var bootstrap conf.Bootstrap
	if err := cfg.Scan(&bootstrap); err != nil {
		cfg.Close()
		return nil, nil, err
	}

	return &bootstrap, func() {
		cfg.Close()
	}, nil
}

var environmentPlaceholderRegexp = regexp.MustCompile(`\${(.*?)}`)

// resolveEnvironmentValues expands ${ENV_NAME:default} placeholders while
// preserving string-valued configuration fields such as DB_PORT and
// COS_APP_ID. Kratos' actual-type resolver converts numeric-looking strings
// into int64 values, which protojson then rejects for string fields. The one
// environment-backed scalar that is intentionally typed is auth.cookie_secure.
func resolveEnvironmentValues(input map[string]any) error {
	mapper := func(name string) string {
		args := strings.SplitN(strings.TrimSpace(name), ":", 2)
		if value, ok := lookupConfigValue(input, args[0]); ok {
			if stringValue, ok := value.(string); ok {
				return stringValue
			}
			return fmt.Sprint(value)
		}
		if len(args) > 1 {
			return args[1]
		}
		return ""
	}

	var resolve func(map[string]any) error
	resolve = func(sub map[string]any) error {
		for key, value := range sub {
			switch typed := value.(type) {
			case string:
				resolved := expandEnvironmentValue(typed, mapper)
				if key == "cookie_secure" {
					if cookieSecure, err := strconv.ParseBool(strings.TrimSpace(resolved)); err == nil {
						sub[key] = cookieSecure
						continue
					}
				}
				sub[key] = resolved
			case map[string]any:
				if err := resolve(typed); err != nil {
					return err
				}
			case []any:
				for index, item := range typed {
					switch itemValue := item.(type) {
					case string:
						typed[index] = expandEnvironmentValue(itemValue, mapper)
					case map[string]any:
						if err := resolve(itemValue); err != nil {
							return err
						}
					}
				}
				sub[key] = typed
			}
		}
		return nil
	}

	return resolve(input)
}

func lookupConfigValue(values map[string]any, path string) (any, bool) {
	var current any = values
	for _, key := range strings.Split(path, ".") {
		mapping, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = mapping[key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func expandEnvironmentValue(value string, mapper func(string) string) string {
	return environmentPlaceholderRegexp.ReplaceAllStringFunc(value, func(placeholder string) string {
		matches := environmentPlaceholderRegexp.FindStringSubmatch(placeholder)
		if len(matches) != 2 {
			return placeholder
		}
		return mapper(matches[1])
	})
}

// normalizeDurationEnvironment converts the human-friendly duration values
// commonly used in .env files (for example, 15m or 168h) to the protobuf JSON
// representation required by google.protobuf.Duration (for example, 900s or
// 604800s). Invalid values are left untouched so the config scanner can return
// its normal validation error.
func normalizeDurationEnvironment() {
	for _, name := range []string{
		"AUTH_ACCESS_TTL",
		"AUTH_REFRESH_TTL",
		"COS_UPLOAD_TTL",
		"COS_URL_TTL",
		"DB_CONN_MAX_LIFETIME",
		"DB_CONN_MAX_IDLE_TIME",
		"DB_CONNECT_TIMEOUT",
		"DB_READ_TIMEOUT",
		"DB_WRITE_TIMEOUT",
	} {
		raw, ok := os.LookupEnv(name)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		duration, err := time.ParseDuration(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		seconds := float64(duration) / float64(time.Second)
		formatted := strconv.FormatFloat(seconds, 'f', -1, 64) + "s"
		_ = os.Setenv(name, formatted)
	}
}
