package botcheck

import (
	"errors"
	"testing"
)

func TestNew(t *testing.T) {
	c, err := New(Config{Provider: "mock", MockPassword: "test-phrase"})
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := c.(Mock); !ok || m.Password != "test-phrase" {
		t.Fatalf("checker = %#v, want Mock with password", c)
	}

	for _, provider := range []string{"", "turnstile"} {
		if _, err := New(Config{Provider: provider}); !errors.Is(err, ErrUnknownProvider) {
			t.Fatalf("provider %q: err = %v, want %v", provider, err, ErrUnknownProvider)
		}
	}
}

func TestMockVerify(t *testing.T) {
	tests := []struct {
		name     string
		password string
		token    string
		want     error
	}{
		{"correct password", "test-phrase", "test-phrase", nil},
		{"wrong password", "test-phrase", "wrong", ErrFailed},
		{"empty token", "test-phrase", "", ErrFailed},
		{"not configured", "", "anything", ErrNotConfigured},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c Checker = Mock{Password: tt.password}
			err := c.Verify(t.Context(), tt.token)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
