/*
Package payment defines the payment-confirmation boundary for paid pinned
listings.

Use [New] with a [Config] to select a [Provider] implementation.
*/
package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors returned by [New] and [Provider.Confirm].
var (
	ErrDeclined         = errors.New("payment declined")
	ErrAlreadyConfirmed = errors.New("payment already confirmed")
	ErrUnknownProvider  = errors.New("unknown payment provider")
)

// MockKeyPrefix is the payment-key prefix accepted by [Mock].
const MockKeyPrefix = "mock_"

// ConfirmRequest holds the server-verified order parameters sent to a payment
// provider during confirmation.
type ConfirmRequest struct {
	PaymentKey string
	OrderID    string
	Amount     int64
}

// Provider confirms a client payment with an external gateway.
type Provider interface {
	// Confirm validates req with the payment provider. It returns [ErrDeclined]
	// when the payment is rejected and [ErrAlreadyConfirmed] if the provider
	// reports a duplicate confirmation.
	Confirm(ctx context.Context, req ConfirmRequest) error
}

// Config configures [New]. Provider is required (currently "mock").
type Config struct {
	// Required: payment provider identifier (currently "mock").
	Provider string
}

// New validates cfg and returns the configured [Provider]. It returns
// [ErrUnknownProvider] when cfg.Provider is empty or unrecognized.
func New(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case "mock":
		return Mock{}, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownProvider, cfg.Provider)
	}
}

// Mock is a test and local-development [Provider] that approves payment keys
// prefixed with [MockKeyPrefix].
type Mock struct{}

// Confirm approves req when PaymentKey has prefix [MockKeyPrefix] and returns
// [ErrDeclined] otherwise.
func (Mock) Confirm(_ context.Context, req ConfirmRequest) error {
	if !strings.HasPrefix(req.PaymentKey, MockKeyPrefix) {
		return ErrDeclined
	}
	return nil
}
