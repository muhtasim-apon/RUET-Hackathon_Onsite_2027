// Package config reads settings from the environment, and from .env on a laptop.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// Config holds every setting the server needs to start.
type Config struct {
	CityEnv     string // "test-runner" or "evaluator": keeps their records apart
	CityURL     string
	CityKey     string
	DatabaseURL string
	Port        string

	// Model keys may be empty. Then that provider is not used.
	MetaAPIKey   string
	ClaudeAPIKey string
	OpenAIAPIKey string

	// The portal's admin. Without these, nobody can sign in as admin.
	AdminEmail    string
	AdminPassword string
	WebDir        string // the built pages
}

// Load reads the settings. Real environment variables win over the .env file.
func Load(envFile string) (Config, error) {
	file, err := readEnvFile(envFile)
	if err != nil {
		return Config{}, err
	}
	get := func(name, fallback string) string {
		if v := os.Getenv(name); v != "" {
			return v
		}
		if v := file[name]; v != "" {
			return v
		}
		return fallback
	}
	cfg := Config{
		CityEnv:     get("CITY_ENV", "test-runner"),
		CityURL:     strings.TrimRight(get("CITY_URL", ""), "/"),
		CityKey:     get("CITY_KEY", ""),
		DatabaseURL: get("DATABASE_URL", ""),
		Port:        get("PORT", "9000"),

		MetaAPIKey:   get("MODEL_API_KEY", ""),
		ClaudeAPIKey: get("CLAUDE_API_KEY", ""),
		OpenAIAPIKey: get("OPENAI_API_KEY", ""),

		AdminEmail:    strings.ToLower(get("ADMIN_EMAIL", "")),
		AdminPassword: get("ADMIN_PASSWORD", ""),
		WebDir:        get("WEB_DIR", "web/dist"),
	}
	var missing []string
	for name, value := range map[string]string{
		"CITY_URL": cfg.CityURL, "CITY_KEY": cfg.CityKey, "DATABASE_URL": cfg.DatabaseURL,
	} {
		if value == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing settings: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

func readEnvFile(path string) (map[string]string, error) {
	values := map[string]string{}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return values, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(lines.Text(), "\ufeff"))
		name, value, found := strings.Cut(line, "=")
		if !found || strings.HasPrefix(line, "#") {
			continue
		}
		values[strings.TrimSpace(name)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return values, lines.Err()
}
