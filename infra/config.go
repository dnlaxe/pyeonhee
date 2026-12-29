package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// Default values applied when optional stack configuration fields are unset.
const (
	defaultFrontendDistPath  = "../frontend/dist"
	defaultBotCheckProvider  = "mock"
	defaultSpamCheckProvider = "none"
	defaultSpamCheckModelID  = "global.amazon.nova-2-lite-v1:0"
	defaultPaymentProvider   = "mock"
	defaultMonthlyBudgetUSD  = 5.0
)

// ErrInvalidConfig reports missing or malformed stack configuration.
var ErrInvalidConfig = errors.New("invalid stack config")

// StackConfig holds normalized, validated deployment settings for InfraStack.
// Start from DefaultStackConfig so non-zero defaults (such as PostingEnabled
// and MonthlyBudgetUSD) are populated explicitly.
type StackConfig struct {
	// Required: allowed browser origins for direct S3 photo uploads.
	UploadCORSOrigins []string

	// Optional: path to built frontend assets (default "../frontend/dist").
	FrontendDistPath string

	// Optional: custom domain and ACM certificate ARN; must be set together.
	SiteDomain         string
	SiteCertificateARN string

	// Optional: API Lambda auth and payment provider settings.
	BotCheckProvider     string // default "mock"
	MockBotCheckPassword string
	SpamCheckProvider    string
	SpamCheckModelID     string
	SpamCheckTimeoutMS   int
	PaymentProvider      string // default "mock"
	PinsEnabled          bool   // default false
	PostingEnabled       bool   // default true

	// Optional: email and reply-relay settings.
	SESFromEmail    string
	MailRelayDomain string
	MailOverrideTo  string

	// Optional: observability settings.
	AlertEmail       string
	MonthlyBudgetUSD float64 // default 5
}

// DefaultStackConfig returns a StackConfig populated with explicit defaults.
// Required fields (such as UploadCORSOrigins) remain unset and must be supplied
// before Validate succeeds.
func DefaultStackConfig() StackConfig {
	return StackConfig{
		FrontendDistPath:  defaultFrontendDistPath,
		BotCheckProvider:  defaultBotCheckProvider,
		SpamCheckProvider: defaultSpamCheckProvider,
		SpamCheckModelID:  defaultSpamCheckModelID,
		PaymentProvider:   defaultPaymentProvider,
		PinsEnabled:       false,
		PostingEnabled:    true,
		MonthlyBudgetUSD:  defaultMonthlyBudgetUSD,
	}
}

// LoadConfigFromEnv reads, normalizes, and validates stack settings from the
// process environment. Intended to be called only from main.
func LoadConfigFromEnv() (StackConfig, error) {
	return loadConfig(os.Getenv)
}

// Validate checks that all required fields are present and mutually consistent,
// returning an error matching ErrInvalidConfig on failure.
func (c StackConfig) Validate() error {
	var errs []error

	if len(c.UploadCORSOrigins) == 0 {
		errs = append(errs, fmt.Errorf("%w: UPLOAD_CORS_ORIGINS must be set (e.g. https://yourdomain.com)", ErrInvalidConfig))
	} else {
		for _, origin := range c.UploadCORSOrigins {
			if strings.TrimSpace(origin) == "" {
				errs = append(errs, fmt.Errorf("%w: UPLOAD_CORS_ORIGINS must not contain blank entries", ErrInvalidConfig))
				break
			}
		}
	}

	if strings.TrimSpace(c.FrontendDistPath) == "" {
		errs = append(errs, fmt.Errorf("%w: FrontendDistPath must be set", ErrInvalidConfig))
	}
	if strings.TrimSpace(c.BotCheckProvider) == "" {
		errs = append(errs, fmt.Errorf("%w: BOT_CHECK_PROVIDER must be set", ErrInvalidConfig))
	}
	switch c.SpamCheckProvider {
	case "none", "mock", "bedrock":
	default:
		errs = append(errs, fmt.Errorf("%w: SPAM_CHECK_PROVIDER must be none, mock, or bedrock", ErrInvalidConfig))
	}
	if c.SpamCheckProvider == "bedrock" && strings.TrimSpace(c.SpamCheckModelID) == "" {
		errs = append(errs, fmt.Errorf("%w: SPAM_CHECK_MODEL_ID must be set when SPAM_CHECK_PROVIDER is bedrock", ErrInvalidConfig))
	}
	if c.SpamCheckTimeoutMS < 0 {
		errs = append(errs, fmt.Errorf("%w: SPAM_CHECK_TIMEOUT_MS must be non-negative", ErrInvalidConfig))
	}
	if strings.TrimSpace(c.PaymentProvider) == "" {
		errs = append(errs, fmt.Errorf("%w: PAYMENT_PROVIDER must be set", ErrInvalidConfig))
	}
	if (c.SiteDomain == "") != (c.SiteCertificateARN == "") {
		errs = append(errs, fmt.Errorf("%w: SITE_DOMAIN and SITE_CERTIFICATE_ARN must both be set or both be empty", ErrInvalidConfig))
	}
	if c.MonthlyBudgetUSD <= 0 || math.IsNaN(c.MonthlyBudgetUSD) || math.IsInf(c.MonthlyBudgetUSD, 0) {
		errs = append(errs, fmt.Errorf("%w: MONTHLY_BUDGET_USD must be a positive number (e.g. 5)", ErrInvalidConfig))
	}

	return errors.Join(errs...)
}

func loadConfig(getenv func(string) string) (StackConfig, error) {
	cfg := DefaultStackConfig()
	cfg.UploadCORSOrigins = parseOriginList(getenv("UPLOAD_CORS_ORIGINS"))
	cfg.SiteDomain = strings.TrimSpace(getenv("SITE_DOMAIN"))
	cfg.SiteCertificateARN = strings.TrimSpace(getenv("SITE_CERTIFICATE_ARN"))
	cfg.BotCheckProvider = cmp.Or(strings.TrimSpace(getenv("BOT_CHECK_PROVIDER")), defaultBotCheckProvider)
	cfg.MockBotCheckPassword = getenv("MOCK_BOT_CHECK_PASSWORD")
	cfg.SpamCheckProvider = strings.ToLower(cmp.Or(strings.TrimSpace(getenv("SPAM_CHECK_PROVIDER")), defaultSpamCheckProvider))
	cfg.SpamCheckModelID = cmp.Or(strings.TrimSpace(getenv("SPAM_CHECK_MODEL_ID")), defaultSpamCheckModelID)
	cfg.PaymentProvider = cmp.Or(strings.TrimSpace(getenv("PAYMENT_PROVIDER")), defaultPaymentProvider)
	cfg.SESFromEmail = strings.TrimSpace(getenv("SES_FROM_EMAIL"))
	cfg.MailRelayDomain = strings.ToLower(strings.TrimSpace(getenv("MAIL_RELAY_DOMAIN")))
	cfg.MailOverrideTo = strings.TrimSpace(getenv("MAIL_OVERRIDE_TO"))
	cfg.AlertEmail = strings.TrimSpace(getenv("ALERT_EMAIL"))

	if raw := strings.TrimSpace(getenv("PINS_ENABLED")); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return StackConfig{}, fmt.Errorf("%w: parse PINS_ENABLED: %w", ErrInvalidConfig, err)
		}
		cfg.PinsEnabled = v
	}
	if raw := strings.TrimSpace(getenv("POSTING_ENABLED")); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return StackConfig{}, fmt.Errorf("%w: parse POSTING_ENABLED: %w", ErrInvalidConfig, err)
		}
		cfg.PostingEnabled = v
	}
	if raw := strings.TrimSpace(getenv("SPAM_CHECK_TIMEOUT_MS")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			return StackConfig{}, fmt.Errorf("%w: parse SPAM_CHECK_TIMEOUT_MS: %w", ErrInvalidConfig, err)
		}
		cfg.SpamCheckTimeoutMS = v
	}
	if raw := strings.TrimSpace(getenv("MONTHLY_BUDGET_USD")); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return StackConfig{}, fmt.Errorf("%w: parse MONTHLY_BUDGET_USD: %w", ErrInvalidConfig, err)
		}
		cfg.MonthlyBudgetUSD = v
	}

	if err := cfg.Validate(); err != nil {
		return StackConfig{}, err
	}
	return cfg, nil
}

func parseOriginList(raw string) []string {
	var origins []string
	for part := range strings.SplitSeq(raw, ",") {
		if o := strings.TrimRight(strings.TrimSpace(part), "/"); o != "" {
			origins = append(origins, o)
		}
	}
	return origins
}
