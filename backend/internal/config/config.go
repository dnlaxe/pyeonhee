/*
Package config loads backend runtime configuration from YAML files and
environment variables.

Call [Load] to start from [Defaults], overlay an optional YAML file when
present, and apply environment variable overrides.
*/
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds application startup settings loaded from defaults, YAML, and
// environment variables.
type Config struct {
	Port                 string   `yaml:"port"`
	TableName            string   `yaml:"table_name"`
	CORSOrigins          []string `yaml:"cors_origins"`
	MediaBaseURL         string   `yaml:"media_base_url"`
	BotCheckProvider     string   `yaml:"bot_check_provider"`
	MockBotCheckPassword string   `yaml:"mock_bot_check_password"`
	PaymentProvider      string   `yaml:"payment_provider"`
	UploadsBucket        string   `yaml:"uploads_bucket"`
	SESFromEmail         string   `yaml:"ses_from_email"`
	PinsEnabled          bool     `yaml:"pins_enabled"`
	PostingEnabled       bool     `yaml:"posting_enabled"`
}

// Defaults returns a [Config] populated with safe local-development defaults.
func Defaults() Config {
	return Config{
		Port:             "3000",
		TableName:        "",
		BotCheckProvider: "mock",
		PaymentProvider:  "mock",
		PinsEnabled:      false,
		PostingEnabled:   true,
	}
}

// Load builds a [Config] from [Defaults], overlays the YAML file at path if it
// exists, and applies environment variable overrides. Missing config files are
// ignored; invalid YAML or boolean environment values return an error.
func Load(path string) (Config, error) {
	cfg := Defaults()

	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	} else if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}

	if err := applyEnv(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func applyEnv(cfg *Config) error {
	if v := os.Getenv("TABLE_NAME"); v != "" {
		cfg.TableName = v
	}

	if v := os.Getenv("PORT"); v != "" {
		cfg.Port = v
	}

	if v := os.Getenv("MEDIA_BASE_URL"); v != "" {
		cfg.MediaBaseURL = v
	}

	if v := os.Getenv("BOT_CHECK_PROVIDER"); v != "" {
		cfg.BotCheckProvider = v
	}

	if v := os.Getenv("MOCK_BOT_CHECK_PASSWORD"); v != "" {
		cfg.MockBotCheckPassword = v
	}

	if v := os.Getenv("PAYMENT_PROVIDER"); v != "" {
		cfg.PaymentProvider = v
	}

	if v := os.Getenv("UPLOADS_BUCKET"); v != "" {
		cfg.UploadsBucket = v
	}

	if v := os.Getenv("SES_FROM_EMAIL"); v != "" {
		cfg.SESFromEmail = v
	}

	if v := strings.TrimSpace(os.Getenv("PINS_ENABLED")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("parse PINS_ENABLED: %w", err)
		}
		cfg.PinsEnabled = b
	}

	if v := strings.TrimSpace(os.Getenv("POSTING_ENABLED")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("parse POSTING_ENABLED: %w", err)
		}
		cfg.PostingEnabled = b
	}
	return nil
}
