package botcheck_test

import (
	"errors"
	"testing"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
)

func TestNew(t *testing.T) {
	t.Parallel()

	c, err := botcheck.New(botcheck.Config{Provider: "mock", MockPassword: "test-phrase"})
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := c.(botcheck.Mock); !ok || m.Password != "test-phrase" {
		t.Fatalf("checker = %#v, want Mock with password", c)
	}

	for _, provider := range []string{"", "turnstile"} {
		if _, err := botcheck.New(botcheck.Config{Provider: provider}); !errors.Is(err, botcheck.ErrUnknownProvider) {
			t.Fatalf("provider %q: err = %v, want %v", provider, err, botcheck.ErrUnknownProvider)
		}
	}
}

func TestMockVerify(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		password string
		token    string
		want     error
	}{
		{"correct password", "test-phrase", "test-phrase", nil},
		{"wrong password", "test-phrase", "wrong", botcheck.ErrFailed},
		{"empty token", "test-phrase", "", botcheck.ErrFailed},
		{"not configured", "", "anything", botcheck.ErrNotConfigured},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c botcheck.Checker = botcheck.Mock{Password: tt.password}
			err := c.Verify(t.Context(), tt.token)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
