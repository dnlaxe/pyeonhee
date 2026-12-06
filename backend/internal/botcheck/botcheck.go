/*
Package botcheck defines the human-verification boundary used on public write
endpoints.

Use [New] with a [Config] to select a [Checker] implementation.
*/
package botcheck

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
)

// Sentinel errors returned by [New] and [Checker.Verify].
var (
	ErrFailed          = errors.New("bot check failed")
	ErrNotConfigured   = errors.New("bot check is not configured")
	ErrUnknownProvider = errors.New("unknown bot check provider")
)

// Checker verifies a client-supplied anti-bot token.
type Checker interface {
	// Verify validates token. It returns [ErrFailed] on mismatch and
	// [ErrNotConfigured] when the checker lacks required credentials.
	Verify(ctx context.Context, token string) error
}

// Config configures [New]. Provider is required (currently "mock").
type Config struct {
	// Required: provider identifier (currently "mock").
	Provider string

	// Optional: shared password used when Provider is "mock".
	MockPassword string
}

// New validates cfg and returns the configured [Checker]. It returns
// [ErrUnknownProvider] when cfg.Provider is empty or unrecognized.
func New(cfg Config) (Checker, error) {
	switch cfg.Provider {
	case "mock":
		return Mock{Password: cfg.MockPassword}, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownProvider, cfg.Provider)
	}
}

// Mock is a constant-time shared-password [Checker] for local and staging use.
type Mock struct {
	Password string
}

// Verify compares token against m.Password in constant time. It returns
// [ErrNotConfigured] when m.Password is empty and [ErrFailed] on mismatch.
func (m Mock) Verify(ctx context.Context, token string) error {
	if m.Password == "" {
		return ErrNotConfigured
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(m.Password)) != 1 {
		return ErrFailed
	}
	return nil
}
