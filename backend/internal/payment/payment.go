package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrDeclined         = errors.New("payment declined")
	ErrAlreadyConfirmed = errors.New("payment already confirmed")
	ErrUnknownProvider  = errors.New("unknown payment provider")
)

const MockKeyPrefix = "mock_"

type ConfirmRequest struct {
	PaymentKey string
	OrderID    string
	Amount     int64
}

type Provider interface {
	Confirm(ctx context.Context, req ConfirmRequest) error
}

type Config struct {
	Provider string
}

func New(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case "mock":
		return Mock{}, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownProvider, cfg.Provider)
	}
}

type Mock struct{}

func (Mock) Confirm(_ context.Context, req ConfirmRequest) error {
	if !strings.HasPrefix(req.PaymentKey, MockKeyPrefix) {
		return ErrDeclined
	}
	return nil
}
