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

func TestLoadMailOverrideTo(t *testing.T) {
	t.Run("defaults to empty", func(t *testing.T) {
		t.Setenv("MAIL_OVERRIDE_TO", "")

		cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailOverrideTo != "" {
			t.Fatalf("MailOverrideTo = %q, want empty", cfg.MailOverrideTo)
		}
	})

	t.Run("loads from YAML", func(t *testing.T) {
		t.Setenv("MAIL_OVERRIDE_TO", "")
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("mail_override_to: yaml@example.com\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailOverrideTo != "yaml@example.com" {
			t.Fatalf("MailOverrideTo = %q, want yaml@example.com", cfg.MailOverrideTo)
		}
	})

	t.Run("env overrides YAML and trims whitespace", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("mail_override_to: yaml@example.com\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MAIL_OVERRIDE_TO", " dev@example.com ")

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailOverrideTo != "dev@example.com" {
			t.Fatalf("MailOverrideTo = %q, want dev@example.com", cfg.MailOverrideTo)
		}
	})
}

func TestLoadAlertsTopicARN(t *testing.T) {
	t.Run("defaults to empty", func(t *testing.T) {
		t.Setenv("ALERTS_TOPIC_ARN", "")

		cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.AlertsTopicARN != "" {
			t.Fatalf("AlertsTopicARN = %q, want empty", cfg.AlertsTopicARN)
		}
	})

	t.Run("loads from YAML", func(t *testing.T) {
		t.Setenv("ALERTS_TOPIC_ARN", "")
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("alerts_topic_arn: arn:aws:sns:ap-northeast-2:123:yaml\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.AlertsTopicARN != "arn:aws:sns:ap-northeast-2:123:yaml" {
			t.Fatalf("AlertsTopicARN = %q, want yaml ARN", cfg.AlertsTopicARN)
		}
	})

	t.Run("env overrides YAML and trims whitespace", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("alerts_topic_arn: arn:aws:sns:ap-northeast-2:123:yaml\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("ALERTS_TOPIC_ARN", " arn:aws:sns:ap-northeast-2:123:env ")

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.AlertsTopicARN != "arn:aws:sns:ap-northeast-2:123:env" {
			t.Fatalf("AlertsTopicARN = %q, want env ARN", cfg.AlertsTopicARN)
		}
	})
}

func TestLoadMailRelayDomain(t *testing.T) {
	t.Run("defaults to empty", func(t *testing.T) {
		t.Setenv("MAIL_RELAY_DOMAIN", "")

		cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailRelayDomain != "" {
			t.Fatalf("MailRelayDomain = %q, want empty", cfg.MailRelayDomain)
		}
	})

	t.Run("loads from YAML", func(t *testing.T) {
		t.Setenv("MAIL_RELAY_DOMAIN", "")
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("mail_relay_domain: reply.pyeonhee.com\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailRelayDomain != "reply.pyeonhee.com" {
			t.Fatalf("MailRelayDomain = %q, want reply.pyeonhee.com", cfg.MailRelayDomain)
		}
	})

	t.Run("env overrides YAML, trims, and lowercases", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("mail_relay_domain: yaml.example.com\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MAIL_RELAY_DOMAIN", " Reply.Pyeonhee.COM ")

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.MailRelayDomain != "reply.pyeonhee.com" {
			t.Fatalf("MailRelayDomain = %q, want reply.pyeonhee.com", cfg.MailRelayDomain)
		}
	})
}

func TestLoadSESConfigurationSet(t *testing.T) {
	t.Run("defaults to empty", func(t *testing.T) {
		t.Setenv("SES_CONFIGURATION_SET", "")

		cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.SESConfigurationSet != "" {
			t.Fatalf("SESConfigurationSet = %q, want empty", cfg.SESConfigurationSet)
		}
	})

	t.Run("loads from YAML", func(t *testing.T) {
		t.Setenv("SES_CONFIGURATION_SET", "")
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("ses_configuration_set: pyeonhee-yaml\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.SESConfigurationSet != "pyeonhee-yaml" {
			t.Fatalf("SESConfigurationSet = %q, want pyeonhee-yaml", cfg.SESConfigurationSet)
		}
	})

	t.Run("env overrides YAML and trims whitespace", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("ses_configuration_set: pyeonhee-yaml\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SES_CONFIGURATION_SET", " pyeonhee-env ")

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.SESConfigurationSet != "pyeonhee-env" {
			t.Fatalf("SESConfigurationSet = %q, want pyeonhee-env", cfg.SESConfigurationSet)
		}
	})
}

func FuzzLoadYAML(f *testing.F) {
	f.Add([]byte("port: \"8080\"\npins_enabled: true\n"))
	f.Add([]byte(""))
	f.Add([]byte(":::not valid yaml:::"))

	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, _ = Load(path)
	})
}
