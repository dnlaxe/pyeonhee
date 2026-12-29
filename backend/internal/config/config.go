package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Port                 string   `yaml:"port"`
	TableName            string   `yaml:"table_name"`
	CORSOrigins          []string `yaml:"cors_origins"`
	SiteURL              string   `yaml:"site_url"`
	BotCheckProvider     string   `yaml:"bot_check_provider"`
	MockBotCheckPassword string   `yaml:"mock_bot_check_password"`
	SpamCheckProvider    string   `yaml:"spam_check_provider"`
	SpamCheckModelID     string   `yaml:"spam_check_model_id"`
	SpamCheckTimeoutMS   int      `yaml:"spam_check_timeout_ms"`
	PaymentProvider      string   `yaml:"payment_provider"`
	UploadsBucket        string   `yaml:"uploads_bucket"`
	SESFromEmail         string   `yaml:"ses_from_email"`
	SESConfigurationSet  string   `yaml:"ses_configuration_set"`
	MailOverrideTo       string   `yaml:"mail_override_to"`
	MailRelayDomain      string   `yaml:"mail_relay_domain"`
	AlertsTopicARN       string   `yaml:"alerts_topic_arn"`
	PinsEnabled          bool     `yaml:"pins_enabled"`
	PostingEnabled       bool     `yaml:"posting_enabled"`
}

func Defaults() Config {
	return Config{
		Port:              "3000",
		TableName:         "",
		BotCheckProvider:  "mock",
		SpamCheckProvider: "none",
		PaymentProvider:   "mock",
		PinsEnabled:       false,
		PostingEnabled:    true,
	}
}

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

	if v := os.Getenv("SITE_URL"); v != "" {
		cfg.SiteURL = v
	}

	if v := os.Getenv("BOT_CHECK_PROVIDER"); v != "" {
		cfg.BotCheckProvider = v
	}

	if v := os.Getenv("MOCK_BOT_CHECK_PASSWORD"); v != "" {
		cfg.MockBotCheckPassword = v
	}

	if v := strings.TrimSpace(os.Getenv("SPAM_CHECK_PROVIDER")); v != "" {
		cfg.SpamCheckProvider = v
	}
	cfg.SpamCheckProvider = strings.ToLower(strings.TrimSpace(cfg.SpamCheckProvider))

	if v := strings.TrimSpace(os.Getenv("SPAM_CHECK_MODEL_ID")); v != "" {
		cfg.SpamCheckModelID = v
	}
	cfg.SpamCheckModelID = strings.TrimSpace(cfg.SpamCheckModelID)

	if v := strings.TrimSpace(os.Getenv("SPAM_CHECK_TIMEOUT_MS")); v != "" {
		ms, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("parse SPAM_CHECK_TIMEOUT_MS: %w", err)
		}
		cfg.SpamCheckTimeoutMS = ms
	}
	if cfg.SpamCheckTimeoutMS < 0 {
		return fmt.Errorf("SPAM_CHECK_TIMEOUT_MS must be non-negative: %d", cfg.SpamCheckTimeoutMS)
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

	if v := strings.TrimSpace(os.Getenv("SES_CONFIGURATION_SET")); v != "" {
		cfg.SESConfigurationSet = v
	}

	if v := strings.TrimSpace(os.Getenv("MAIL_OVERRIDE_TO")); v != "" {
		cfg.MailOverrideTo = v
	}

	if v := strings.TrimSpace(os.Getenv("MAIL_RELAY_DOMAIN")); v != "" {
		cfg.MailRelayDomain = v
	}
	cfg.MailRelayDomain = strings.ToLower(strings.TrimSpace(cfg.MailRelayDomain))

	if v := strings.TrimSpace(os.Getenv("ALERTS_TOPIC_ARN")); v != "" {
		cfg.AlertsTopicARN = v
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
