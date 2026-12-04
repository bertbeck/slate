// Package config resolves the runtime configuration from the environment
// (and a .env file when one is present next to the binary).
package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Version is reported by GET /health. The build can stamp it via -ldflags.
var Version = "0.1.0"

// Config is the fully-resolved runtime configuration.
type Config struct {
	Port        string
	Env         string
	DatabaseURL string
	JWTSecret   string
	// AppBaseURL is where the Flutter app lives; magic links and invitations point at it.
	AppBaseURL  string
	CORSOrigins []string
	Seed        bool
	LogLevel    slog.Level

	GoogleClientID string

	// Mail: log | smtp
	MailProvider string
	SMTPHost     string
	SMTPPort     string
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
	ResendAPIKey string
	MailFrom     string

	// AttachmentsDir is where uploaded files live on disk.
	AttachmentsDir string
	// WebDir, when set, is a built Flutter web app served at "/".
	WebDir string
	// DigestEnabled turns the daily-digest ticker on.
	DigestEnabled bool

	// Plugins lists the compiled-in plugins to load, by ID (env PLUGINS,
	// comma-separated, empty = none). This is the plugin feature flag.
	Plugins []string
}

// Load reads .env (best effort) and then the process environment.
func Load() *Config {
	if err := godotenv.Load(); err == nil {
		slog.Info("loaded .env file")
	}
	return &Config{
		Port:        env("PORT", "8030"),
		Env:         env("ENV", "development"),
		DatabaseURL: env("DATABASE_URL", "postgres://bert:bert-tenfins@localhost:5433/slate?sslmode=disable"),
		JWTSecret:   env("JWT_SECRET", "dev-secret-change-me"),
		AppBaseURL:  strings.TrimRight(env("APP_BASE_URL", "http://localhost:3030"), "/"),
		CORSOrigins: splitList(env("CORS_ORIGINS", "*")),
		Seed:        envBool("SEED", true),
		LogLevel:    parseLevel(env("LOG_LEVEL", "info")),

		GoogleClientID: env("GOOGLE_CLIENT_ID", ""),

		MailProvider: strings.ToLower(env("MAIL_PROVIDER", "log")),
		SMTPHost:     env("SMTP_HOST", ""),
		SMTPPort:     env("SMTP_PORT", "587"),
		SMTPUser:     env("SMTP_USER", ""),
		SMTPPassword: env("SMTP_PASSWORD", ""),
		SMTPFrom:     env("SMTP_FROM", "Slate <no-reply@slate.local>"),
		ResendAPIKey: env("RESEND_API_KEY", ""),
		MailFrom:     env("MAIL_FROM", ""),

		AttachmentsDir: env("ATTACHMENTS_DIR", "./data/attachments"),
		WebDir:         env("WEB_DIR", ""),
		DigestEnabled:  envBool("DIGEST_ENABLED", true),
		Plugins:        splitIDs(env("PLUGINS", "")),
	}
}

// IsDev reports whether we are running outside production.
func (c *Config) IsDev() bool { return c.Env != "production" }

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envBool(key string, def bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	v, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return def
	}
	return v
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{"*"}
	}
	return out
}

func parseLevel(raw string) slog.Level {
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// splitIDs splits a comma-separated list, dropping blanks (no "*" fallback).
func splitIDs(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}
