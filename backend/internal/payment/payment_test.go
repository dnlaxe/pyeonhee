package payment_test

import (
	"errors"
	"testing"

	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
)

func TestNew(t *testing.T) {
	t.Parallel()

	p, err := payment.New(payment.Config{Provider: "mock"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(payment.Mock); !ok {
		t.Fatalf("provider = %T, want Mock", p)
	}

	for _, provider := range []string{"", "tosss"} {
		if _, err := payment.New(payment.Config{Provider: provider}); !errors.Is(err, payment.ErrUnknownProvider) {
			t.Fatalf("provider %q: err = %v, want %v", provider, err, payment.ErrUnknownProvider)
		}
	}
}

func TestMockConfirm(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		key  string
		want error
	}{
		{"mock key", "mock_abc123", nil},
		{"real-looking key", "tgen_20261014abc", payment.ErrDeclined},
		{"empty key", "", payment.ErrDeclined},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var p payment.Provider = payment.Mock{}
			err := p.Confirm(t.Context(), payment.ConfirmRequest{
				PaymentKey: tt.key,
				OrderID:    "order_1",
				Amount:     5000,
			})
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
