// Package config reads the process environment. Variable names match the Laravel app, so the
// same production environment file works for both while the PHP stack remains the rollback path.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/bcosta19/gblog/internal/laravelcompat"
)

type Config struct {
	Env          string // APP_ENV: production | local | testing
	Key          []byte // APP_KEY
	PreviousKeys [][]byte
	DBPath       string // DB_DATABASE
	Listen       string // GBLOG_LISTEN
	SecureCookie bool   // GBLOG_SECURE_COOKIES
	Locale       string // APP_LOCALE: language of messages written outside a request (CLI, scheduler)
}

func (c Config) Production() bool { return c.Env == "production" }

// Load reads the environment. APP_KEY is required because sessions and the stored mail API key
// depend on it.
func Load() (Config, error) {
	c := Config{
		Env:          getenv("APP_ENV", "production"),
		DBPath:       getenv("DB_DATABASE", "database/database.sqlite"),
		Listen:       getenv("GBLOG_LISTEN", ":8080"),
		SecureCookie: getenv("GBLOG_SECURE_COOKIES", "false") == "true",
		Locale:       getenv("APP_LOCALE", "en"),
	}
	raw := os.Getenv("APP_KEY")
	if raw == "" {
		return c, errors.New("APP_KEY is not set")
	}
	key, err := laravelcompat.ParseKey(raw)
	if err != nil {
		return c, err
	}
	c.Key = key
	for _, prev := range strings.Split(os.Getenv("APP_PREVIOUS_KEYS"), ",") {
		if prev = strings.TrimSpace(prev); prev == "" {
			continue
		}
		k, err := laravelcompat.ParseKey(prev)
		if err != nil {
			return c, fmt.Errorf("APP_PREVIOUS_KEYS: %w", err)
		}
		c.PreviousKeys = append(c.PreviousKeys, k)
	}
	return c, nil
}

func getenv(name, fallback string) string {
	if v, ok := os.LookupEnv(name); ok && v != "" {
		return v
	}
	return fallback
}
