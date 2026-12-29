package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFeatureGateDefaults(t *testing.T) {
	t.Setenv("PINS_ENABLED", "")
	t.Setenv("POSTING_ENABLED", "")

	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.PinsEnabled {
		t.Fatal("PinsEnabled = true, want false by default")
	}
	if !cfg.PostingEnabled {
		t.Fatal("PostingEnabled = false, want true by default")
	}
}

func TestLoadFeatureGateEnvOverridesYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("pins_enabled: false\nposting_enabled: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PINS_ENABLED", "true")
	t.Setenv("POSTING_ENABLED", "false")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.PinsEnabled {
		t.Fatal("PinsEnabled = false, want true from env")
	}
	if cfg.PostingEnabled {
		t.Fatal("PostingEnabled = true, want false from env")
	}
}

func TestLoadRejectsInvalidBoolEnv(t *testing.T) {
	t.Setenv("POSTING_ENABLED", "flase")
	t.Setenv("PINS_ENABLED", "")

	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("expected error for invalid POSTING_ENABLED bool, got nil")
	}
}

func TestLoadStringFields(t *testing.T) {
	const yamlBody = "" +
		"mail_override_to: yaml@example.com\n" +
		"alerts_topic_arn: arn:aws:sns:ap-northeast-2:123:yaml\n" +
		"mail_relay_domain: reply.pyeonhee.com\n" +
		"ses_configuration_set: pyeonhee-yaml\n"

	t.Run("defaults to empty", func(t *testing.T) {
		for _, k := range []string{"MAIL_OVERRIDE_TO", "ALERTS_TOPIC_ARN", "MAIL_RELAY_DOMAIN", "SES_CONFIGURATION_SET"} {
			t.Setenv(k, "")
		}
		cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailOverrideTo != "" || cfg.AlertsTopicARN != "" || cfg.MailRelayDomain != "" || cfg.SESConfigurationSet != "" {
			t.Fatalf("expected empty string fields, got %+v", cfg)
		}
	})

	t.Run("loads from YAML", func(t *testing.T) {
		for _, k := range []string{"MAIL_OVERRIDE_TO", "ALERTS_TOPIC_ARN", "MAIL_RELAY_DOMAIN", "SES_CONFIGURATION_SET"} {
			t.Setenv(k, "")
		}
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(yamlBody), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailOverrideTo != "yaml@example.com" ||
			cfg.AlertsTopicARN != "arn:aws:sns:ap-northeast-2:123:yaml" ||
			cfg.MailRelayDomain != "reply.pyeonhee.com" ||
			cfg.SESConfigurationSet != "pyeonhee-yaml" {
			t.Fatalf("unexpected YAML config: %+v", cfg)
		}
	})

	t.Run("env overrides YAML, trims, and lowercases relay domain", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(yamlBody), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MAIL_OVERRIDE_TO", " dev@example.com ")
		t.Setenv("ALERTS_TOPIC_ARN", " arn:aws:sns:ap-northeast-2:123:env ")
		t.Setenv("MAIL_RELAY_DOMAIN", " Reply.Pyeonhee.COM ")
		t.Setenv("SES_CONFIGURATION_SET", " pyeonhee-env ")

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailOverrideTo != "dev@example.com" ||
			cfg.AlertsTopicARN != "arn:aws:sns:ap-northeast-2:123:env" ||
			cfg.MailRelayDomain != "reply.pyeonhee.com" ||
			cfg.SESConfigurationSet != "pyeonhee-env" {
			t.Fatalf("unexpected env-overridden config: %+v", cfg)
		}
	})
}

func TestLoadSpamCheckFields(t *testing.T) {
	const yamlBody = "" +
		"spam_check_provider: mock\n" +
		"spam_check_model_id: us.amazon.nova-2-lite-v1:0\n" +
		"spam_check_timeout_ms: 4000\n"

	clearEnv := func(t *testing.T) {
		t.Helper()
		for _, k := range []string{"SPAM_CHECK_PROVIDER", "SPAM_CHECK_MODEL_ID", "SPAM_CHECK_TIMEOUT_MS"} {
			t.Setenv(k, "")
		}
	}

	t.Run("defaults", func(t *testing.T) {
		clearEnv(t)
		cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.SpamCheckProvider != "none" || cfg.SpamCheckModelID != "" || cfg.SpamCheckTimeoutMS != 0 {
			t.Fatalf("unexpected defaults: %+v", cfg)
		}
	})

	t.Run("loads from YAML", func(t *testing.T) {
		clearEnv(t)
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(yamlBody), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.SpamCheckProvider != "mock" || cfg.SpamCheckModelID != "us.amazon.nova-2-lite-v1:0" || cfg.SpamCheckTimeoutMS != 4000 {
			t.Fatalf("unexpected YAML config: %+v", cfg)
		}
	})

	t.Run("env overrides YAML and trims", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(yamlBody), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SPAM_CHECK_PROVIDER", " Bedrock ")
		t.Setenv("SPAM_CHECK_MODEL_ID", " global.amazon.nova-2-lite-v1:0 ")
		t.Setenv("SPAM_CHECK_TIMEOUT_MS", " 6500 ")

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.SpamCheckProvider != "bedrock" || cfg.SpamCheckModelID != "global.amazon.nova-2-lite-v1:0" || cfg.SpamCheckTimeoutMS != 6500 {
			t.Fatalf("unexpected env config: %+v", cfg)
		}
	})

	t.Run("rejects invalid or negative timeout", func(t *testing.T) {
		for _, val := range []string{"abc", "-100"} {
			clearEnv(t)
			t.Setenv("SPAM_CHECK_TIMEOUT_MS", val)
			if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
				t.Fatalf("SPAM_CHECK_TIMEOUT_MS=%q: expected error, got nil", val)
			}
		}

		clearEnv(t)
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("spam_check_timeout_ms: -1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Fatal("negative YAML timeout: expected error, got nil")
		}
	})
}
