// Package config reads server settings from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting. Secrets are read here and nowhere else.
type Config struct {
	Port            string
	DatabaseURL     string
	MaxConnections  int32
	Production      bool
	GoogleClientIDs []string
	AllowedEmails   []string // who may sign in; empty means everybody
	WebOrigins      []string
	TrustedProxies  []string
	ClientIPHeader  string
	DevLogin        bool
	RecurringEvery  time.Duration
	AI              AI
}

// AI configures the assistant module.
type AI struct {
	Enabled         bool
	BaseURL         string
	APIKey          string
	Model           string
	ReasoningEffort string
	MaxConcurrent   int
	TurnTimeout     time.Duration
	MessagesPerMin  int
	DailyTokens     int
}

// Load reads and validates the configuration.
//
// getenv is os.Getenv in production and a map lookup in tests. It returns an error
// listing every problem, so a bad deployment fails at start instead of at first use.
func Load(getenv func(string) string) (Config, error) {
	reader := reader{getenv: getenv}
	cfg := Config{
		Port:            reader.text("PORT", "8080"),
		DatabaseURL:     reader.text("DATABASE_URL", ""),
		MaxConnections:  int32(reader.number("DATABASE_MAX_CONNECTIONS", 20)),
		Production:      reader.text("APP_ENV", "production") != "development",
		GoogleClientIDs: reader.list("GOOGLE_CLIENT_ID"),
		AllowedEmails:   reader.list("ALLOWED_EMAILS"),
		WebOrigins:      reader.list("WEB_ORIGINS"),
		TrustedProxies:  reader.list("TRUSTED_PROXIES"),
		ClientIPHeader:  reader.text("CLIENT_IP_HEADER", ""),
		DevLogin:        reader.flag("DEV_LOGIN", false),
		RecurringEvery:  time.Duration(reader.number("RECURRING_INTERVAL_SECONDS", 300)) * time.Second,
		AI: AI{
			Enabled:         reader.flag("AI_ENABLED", true),
			BaseURL:         strings.TrimRight(reader.text("AI_BASE_URL", "https://api.openai.com/v1"), "/"),
			APIKey:          reader.text("AI_API_KEY", ""),
			Model:           reader.text("AI_MODEL", ""),
			ReasoningEffort: reader.text("AI_REASONING_EFFORT", ""),
			MaxConcurrent:   reader.number("AI_MAX_CONCURRENT", 8),
			TurnTimeout:     time.Duration(reader.number("AI_TURN_TIMEOUT_SECONDS", 60)) * time.Second,
			MessagesPerMin:  reader.number("AI_MESSAGES_PER_MINUTE", 12),
			DailyTokens:     reader.number("AI_DAILY_TOKENS", 1_000_000),
		},
	}
	// Without a key and a model the assistant is off; everything else still runs.
	if cfg.AI.APIKey == "" || cfg.AI.Model == "" {
		cfg.AI.Enabled = false
	}
	reader.require(cfg.DatabaseURL != "", "DATABASE_URL is required")
	reader.require(cfg.MaxConnections > 0 && cfg.RecurringEvery > 0, "limits must be positive")
	reader.require(cfg.AI.MaxConcurrent > 0 && cfg.AI.TurnTimeout > 0, "AI limits must be positive")
	if cfg.Production {
		reader.require(!cfg.DevLogin, "DEV_LOGIN is not allowed in production")
		reader.require(len(cfg.GoogleClientIDs) > 0, "GOOGLE_CLIENT_ID is required in production")
		reader.require(len(cfg.WebOrigins) > 0, "WEB_ORIGINS is required in production")
		reader.require(!slices.Contains(cfg.WebOrigins, "*"), "WEB_ORIGINS cannot be a wildcard")
	}
	return cfg, errors.Join(reader.problems...)
}

// FromEnvironment loads the configuration of the running process.
func FromEnvironment() (Config, error) { return Load(os.Getenv) }

// reader collects problems while reading variables.
type reader struct {
	getenv   func(string) string
	problems []error
}

func (r *reader) require(ok bool, message string) {
	if !ok {
		r.problems = append(r.problems, errors.New(message))
	}
}

func (r *reader) text(name, fallback string) string {
	if value := strings.TrimSpace(r.getenv(name)); value != "" {
		return value
	}
	return fallback
}

func (r *reader) number(name string, fallback int) int {
	value, err := strconv.Atoi(r.text(name, strconv.Itoa(fallback)))
	if err != nil {
		r.problems = append(r.problems, fmt.Errorf("%s must be a number", name))
	}
	return value
}

func (r *reader) flag(name string, fallback bool) bool {
	value, err := strconv.ParseBool(r.text(name, strconv.FormatBool(fallback)))
	if err != nil {
		r.problems = append(r.problems, fmt.Errorf("%s must be true or false", name))
	}
	return value
}

func (r *reader) list(name string) []string {
	var values []string
	for part := range strings.SplitSeq(r.getenv(name), ",") {
		if part = strings.TrimRight(strings.TrimSpace(part), "/"); part != "" {
			values = append(values, part)
		}
	}
	return values
}
