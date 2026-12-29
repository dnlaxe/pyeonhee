package main

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
)

func mapGetenv(env map[string]string) func(string) string {
	return func(key string) string {
		return env[key]
	}
}

func validTestConfig() StackConfig {
	cfg := DefaultStackConfig()
	cfg.UploadCORSOrigins = []string{"https://example.com"}
	return cfg
}

func TestLoadConfigDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := loadConfig(mapGetenv(map[string]string{
		"UPLOAD_CORS_ORIGINS": "https://example.com",
	}))
	if err != nil {
		t.Fatalf("loadConfig() unexpected error: %v", err)
	}

	if !slices.Equal(cfg.UploadCORSOrigins, []string{"https://example.com"}) {
		t.Errorf("UploadCORSOrigins = %v, want [https://example.com]", cfg.UploadCORSOrigins)
	}
	if cfg.FrontendDistPath != "../frontend/dist" {
		t.Errorf("FrontendDistPath = %q, want %q", cfg.FrontendDistPath, "../frontend/dist")
	}
	if cfg.BotCheckProvider != "mock" {
		t.Errorf("BotCheckProvider = %q, want %q", cfg.BotCheckProvider, "mock")
	}
	if cfg.SpamCheckProvider != "none" {
		t.Errorf("SpamCheckProvider = %q, want %q", cfg.SpamCheckProvider, "none")
	}
	if cfg.SpamCheckModelID != "global.amazon.nova-2-lite-v1:0" {
		t.Errorf("SpamCheckModelID = %q, want %q", cfg.SpamCheckModelID, "global.amazon.nova-2-lite-v1:0")
	}
	if cfg.SpamCheckTimeoutMS != 0 {
		t.Errorf("SpamCheckTimeoutMS = %d, want 0", cfg.SpamCheckTimeoutMS)
	}
	if cfg.PaymentProvider != "mock" {
		t.Errorf("PaymentProvider = %q, want %q", cfg.PaymentProvider, "mock")
	}
	if cfg.PinsEnabled {
		t.Errorf("PinsEnabled = true, want false")
	}
	if !cfg.PostingEnabled {
		t.Errorf("PostingEnabled = false, want true")
	}
	if cfg.MonthlyBudgetUSD != 5 {
		t.Errorf("MonthlyBudgetUSD = %v, want 5", cfg.MonthlyBudgetUSD)
	}
	if cfg.SiteDomain != "" || cfg.SiteCertificateARN != "" || cfg.SESFromEmail != "" ||
		cfg.MailRelayDomain != "" || cfg.MailOverrideTo != "" || cfg.AlertEmail != "" ||
		cfg.MockBotCheckPassword != "" {
		t.Errorf("expected empty optional fields, got %+v", cfg)
	}
}

func TestLoadConfigNormalization(t *testing.T) {
	t.Parallel()

	t.Run("multiple CORS origins trimmed and trailing slashes stripped", func(t *testing.T) {
		t.Parallel()
		cfg, err := loadConfig(mapGetenv(map[string]string{
			"UPLOAD_CORS_ORIGINS": " https://a.example.com/ , , https://b.example.com/// ",
		}))
		if err != nil {
			t.Fatalf("loadConfig() unexpected error: %v", err)
		}
		want := []string{"https://a.example.com", "https://b.example.com"}
		if !slices.Equal(cfg.UploadCORSOrigins, want) {
			t.Errorf("UploadCORSOrigins = %v, want %v", cfg.UploadCORSOrigins, want)
		}
	})

	t.Run("trims fields and lowercases mail relay domain", func(t *testing.T) {
		t.Parallel()
		cfg, err := loadConfig(mapGetenv(map[string]string{
			"UPLOAD_CORS_ORIGINS":   "https://example.com",
			"SES_FROM_EMAIL":        " noreply@example.com ",
			"MAIL_OVERRIDE_TO":      " dev@example.com ",
			"MAIL_RELAY_DOMAIN":     " Reply.Example.COM ",
			"SITE_DOMAIN":           " example.com ",
			"SITE_CERTIFICATE_ARN":  " arn:aws:acm:us-east-1:123:certificate/abc ",
			"ALERT_EMAIL":           " alerts@example.com ",
			"BOT_CHECK_PROVIDER":    " turnstile ",
			"SPAM_CHECK_PROVIDER":   " Bedrock ",
			"SPAM_CHECK_MODEL_ID":   " us.amazon.nova-2-lite-v1:0 ",
			"SPAM_CHECK_TIMEOUT_MS": " 6000 ",
			"PAYMENT_PROVIDER":      " toss ",
		}))
		if err != nil {
			t.Fatalf("loadConfig() unexpected error: %v", err)
		}
		if cfg.SESFromEmail != "noreply@example.com" {
			t.Errorf("SESFromEmail = %q, want %q", cfg.SESFromEmail, "noreply@example.com")
		}
		if cfg.MailOverrideTo != "dev@example.com" {
			t.Errorf("MailOverrideTo = %q, want %q", cfg.MailOverrideTo, "dev@example.com")
		}
		if cfg.MailRelayDomain != "reply.example.com" {
			t.Errorf("MailRelayDomain = %q, want %q", cfg.MailRelayDomain, "reply.example.com")
		}
		if cfg.SiteDomain != "example.com" {
			t.Errorf("SiteDomain = %q, want %q", cfg.SiteDomain, "example.com")
		}
		if cfg.SiteCertificateARN != "arn:aws:acm:us-east-1:123:certificate/abc" {
			t.Errorf("SiteCertificateARN = %q", cfg.SiteCertificateARN)
		}
		if cfg.AlertEmail != "alerts@example.com" {
			t.Errorf("AlertEmail = %q, want %q", cfg.AlertEmail, "alerts@example.com")
		}
		if cfg.BotCheckProvider != "turnstile" {
			t.Errorf("BotCheckProvider = %q, want %q", cfg.BotCheckProvider, "turnstile")
		}
		if cfg.SpamCheckProvider != "bedrock" {
			t.Errorf("SpamCheckProvider = %q, want %q", cfg.SpamCheckProvider, "bedrock")
		}
		if cfg.SpamCheckModelID != "us.amazon.nova-2-lite-v1:0" {
			t.Errorf("SpamCheckModelID = %q, want %q", cfg.SpamCheckModelID, "us.amazon.nova-2-lite-v1:0")
		}
		if cfg.SpamCheckTimeoutMS != 6000 {
			t.Errorf("SpamCheckTimeoutMS = %d, want 6000", cfg.SpamCheckTimeoutMS)
		}
		if cfg.PaymentProvider != "toss" {
			t.Errorf("PaymentProvider = %q, want %q", cfg.PaymentProvider, "toss")
		}
	})

	t.Run("whitespace-only optional values fall back to defaults", func(t *testing.T) {
		t.Parallel()
		cfg, err := loadConfig(mapGetenv(map[string]string{
			"UPLOAD_CORS_ORIGINS":   "https://example.com",
			"BOT_CHECK_PROVIDER":    "   ",
			"SPAM_CHECK_PROVIDER":   "   ",
			"SPAM_CHECK_MODEL_ID":   "   ",
			"SPAM_CHECK_TIMEOUT_MS": "   ",
			"PAYMENT_PROVIDER":      "   ",
			"MONTHLY_BUDGET_USD":    "   ",
			"PINS_ENABLED":          "   ",
			"POSTING_ENABLED":       "   ",
		}))
		if err != nil {
			t.Fatalf("loadConfig() unexpected error: %v", err)
		}
		if cfg.BotCheckProvider != "mock" || cfg.SpamCheckProvider != "none" ||
			cfg.SpamCheckModelID != "global.amazon.nova-2-lite-v1:0" || cfg.SpamCheckTimeoutMS != 0 ||
			cfg.PaymentProvider != "mock" || cfg.MonthlyBudgetUSD != 5 ||
			cfg.PinsEnabled || !cfg.PostingEnabled {
			t.Errorf("unexpected defaults after whitespace: %+v", cfg)
		}
	})

	t.Run("preserves mock bot check password verbatim", func(t *testing.T) {
		t.Parallel()
		cfg, err := loadConfig(mapGetenv(map[string]string{
			"UPLOAD_CORS_ORIGINS":     "https://example.com",
			"MOCK_BOT_CHECK_PASSWORD": "  pass with spaces  ",
		}))
		if err != nil {
			t.Fatalf("loadConfig() unexpected error: %v", err)
		}
		if cfg.MockBotCheckPassword != "  pass with spaces  " {
			t.Errorf("MockBotCheckPassword = %q, want verbatim value", cfg.MockBotCheckPassword)
		}
	})

	t.Run("explicit boolean and budget overrides", func(t *testing.T) {
		t.Parallel()
		cfg, err := loadConfig(mapGetenv(map[string]string{
			"UPLOAD_CORS_ORIGINS": "https://example.com",
			"PINS_ENABLED":        "true",
			"POSTING_ENABLED":     "false",
			"MONTHLY_BUDGET_USD":  "15.5",
		}))
		if err != nil {
			t.Fatalf("loadConfig() unexpected error: %v", err)
		}
		if !cfg.PinsEnabled || cfg.PostingEnabled || cfg.MonthlyBudgetUSD != 15.5 {
			t.Errorf("got pins=%v posting=%v budget=%v, want true/false/15.5",
				cfg.PinsEnabled, cfg.PostingEnabled, cfg.MonthlyBudgetUSD)
		}
	})
}

func TestLoadConfigInvalidEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
	}{
		{"missing CORS origins", map[string]string{}},
		{"blank CORS origins", map[string]string{"UPLOAD_CORS_ORIGINS": " , / , "}},
		{"non-numeric budget", map[string]string{"UPLOAD_CORS_ORIGINS": "https://example.com", "MONTHLY_BUDGET_USD": "abc"}},
		{"invalid PINS_ENABLED", map[string]string{"UPLOAD_CORS_ORIGINS": "https://example.com", "PINS_ENABLED": "nope"}},
		{"invalid POSTING_ENABLED", map[string]string{"UPLOAD_CORS_ORIGINS": "https://example.com", "POSTING_ENABLED": "flase"}},
		{"invalid SPAM_CHECK_PROVIDER", map[string]string{"UPLOAD_CORS_ORIGINS": "https://example.com", "SPAM_CHECK_PROVIDER": "openai"}},
		{"non-numeric SPAM_CHECK_TIMEOUT_MS", map[string]string{"UPLOAD_CORS_ORIGINS": "https://example.com", "SPAM_CHECK_TIMEOUT_MS": "abc"}},
		{"negative SPAM_CHECK_TIMEOUT_MS", map[string]string{"UPLOAD_CORS_ORIGINS": "https://example.com", "SPAM_CHECK_TIMEOUT_MS": "-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := loadConfig(mapGetenv(tt.env))
			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("loadConfig() err = %v, want %v", err, ErrInvalidConfig)
			}
		})
	}
}

func TestStackConfigValidate(t *testing.T) {
	t.Parallel()

	t.Run("valid config", func(t *testing.T) {
		t.Parallel()
		if err := validTestConfig().Validate(); err != nil {
			t.Fatalf("Validate() unexpected error: %v", err)
		}
	})

	invalidCases := []struct {
		name   string
		mutate func(*StackConfig)
	}{
		{"empty CORS origins", func(c *StackConfig) { c.UploadCORSOrigins = nil }},
		{"blank CORS origin entry", func(c *StackConfig) { c.UploadCORSOrigins = []string{"https://example.com", "   "} }},
		{"empty frontend dist path", func(c *StackConfig) { c.FrontendDistPath = "" }},
		{"empty bot check provider", func(c *StackConfig) { c.BotCheckProvider = "" }},
		{"empty payment provider", func(c *StackConfig) { c.PaymentProvider = "" }},
		{"unknown spam check provider", func(c *StackConfig) { c.SpamCheckProvider = "openai" }},
		{"bedrock without model ID", func(c *StackConfig) { c.SpamCheckProvider = "bedrock"; c.SpamCheckModelID = "" }},
		{"negative spam check timeout", func(c *StackConfig) { c.SpamCheckTimeoutMS = -5 }},
		{"site domain without cert", func(c *StackConfig) { c.SiteDomain = "example.com" }},
		{"cert without site domain", func(c *StackConfig) { c.SiteCertificateARN = "arn:aws:acm:us-east-1:123:certificate/abc" }},
		{"zero budget", func(c *StackConfig) { c.MonthlyBudgetUSD = 0 }},
		{"negative budget", func(c *StackConfig) { c.MonthlyBudgetUSD = -1 }},
		{"NaN budget", func(c *StackConfig) { c.MonthlyBudgetUSD = math.NaN() }},
		{"Inf budget", func(c *StackConfig) { c.MonthlyBudgetUSD = math.Inf(1) }},
	}

	for _, tt := range invalidCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := validTestConfig()
			tt.mutate(&cfg)
			if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("Validate() err = %v, want %v", err, ErrInvalidConfig)
			}
		})
	}

	t.Run("joins multiple validation errors", func(t *testing.T) {
		t.Parallel()
		err := (StackConfig{}).Validate()
		if !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("Validate() err = %v, want %v", err, ErrInvalidConfig)
		}
		msg := err.Error()
		for _, want := range []string{"UPLOAD_CORS_ORIGINS", "MONTHLY_BUDGET_USD"} {
			if !strings.Contains(msg, want) {
				t.Errorf("Validate() error %q missing %q", msg, want)
			}
		}
	})
}
