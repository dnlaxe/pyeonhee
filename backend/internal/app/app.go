/*
Package app implements the Pyeonhee HTTP API handlers, input validation, and
routing.

Construct an [*App] with [New] and a [Config] containing injected dependencies,
then call [App.NewRouter] to obtain the configured [http.Handler].
*/
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

// ErrInvalidConfig is returned by [New] when required configuration is missing
// or inconsistent.
var ErrInvalidConfig = errors.New("invalid config")

var _ Store = (*store.Store)(nil)

// ListingReader reads published listings and individual items from persistence.
type ListingReader interface {
	ListPublishedListings(ctx context.Context) (store.PublishedListings, error)
	GetJob(ctx context.Context, id string) (store.JobItem, error)
	GetMarket(ctx context.Context, id string) (store.MarketItem, error)
	GetService(ctx context.Context, id string) (store.ServiceItem, error)
}

// ListingWriter creates new draft listings and user reports in persistence.
type ListingWriter interface {
	PutJob(ctx context.Context, item store.JobItem) error
	PutMarket(ctx context.Context, item store.MarketItem) error
	PutService(ctx context.Context, item store.ServiceItem) error
	PutReport(ctx context.Context, item store.ReportItem) error
}

// ListingLifecycle manages order assignment, publication, and takedown transitions.
type ListingLifecycle interface {
	SetOrder(ctx context.Context, pk, prevOrderID, orderID string, amount int64) error
	Publish(ctx context.Context, pk, orderID, paymentKey string, p store.PublishParams) error
	PublishFree(ctx context.Context, pk string, p store.PublishParams) error
	Remove(ctx context.Context, pk, manageTokenHash, removedAt string, ttl int64) error
}

// Store is the full persistence contract required by [App], composed of
// [ListingReader], [ListingWriter], and [ListingLifecycle].
type Store interface {
	ListingReader
	ListingWriter
	ListingLifecycle
}

// Config configures [New]. A zero-value Config is invalid; at minimum Store
// must be provided (and Payments when PinsEnabled is true).
// [New] defensively clones CORSOrigins so later caller mutations have no effect.
type Config struct {
	// Required: listing and report persistence backend.
	Store Store

	// Required when PinsEnabled is true: payment confirmation provider.
	Payments payment.Provider

	// Optional: anti-bot verifier; nil defaults to an unconfigured [botcheck.Mock].
	BotCheck botcheck.Checker

	// Optional: S3 photo upload store; nil disables photo presigning/promotion.
	Photos PhotoStore

	// Optional: transactional email sender; nil defaults to [mail.Nop].
	Mail mail.Sender

	// Optional: structured logger; nil defaults to [slog.DiscardHandler].
	Logger *slog.Logger

	// Optional: allowed CORS origins; empty disables CORS middleware.
	CORSOrigins []string

	// Optional: base URL prepended to relative media keys and email links.
	MediaBaseURL string

	// Optional: enables paid pinned listings and payment endpoints.
	PinsEnabled bool

	// Optional: temporarily rejects new drafts, checkouts, and free publishes with 503.
	PostingPaused bool
}

// App coordinates HTTP handlers and injected backend dependencies.
type App struct {
	store         Store
	corsOrigins   []string
	mediaBaseURL  string
	payments      payment.Provider
	botCheck      botcheck.Checker
	photos        PhotoStore
	mail          mail.Sender
	log           *slog.Logger
	pinsEnabled   bool
	postingPaused bool
}

// New validates cfg, applies safe defaults for optional dependencies, and
// returns a concrete [*App]. Returns [ErrInvalidConfig] when cfg.Store is nil
// or when cfg.PinsEnabled is true without cfg.Payments.
func New(cfg Config) (*App, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: store is required", ErrInvalidConfig)
	}
	if cfg.PinsEnabled && cfg.Payments == nil {
		return nil, fmt.Errorf("%w: payments provider is required when pins are enabled", ErrInvalidConfig)
	}

	mailer := cfg.Mail
	if mailer == nil {
		mailer = mail.Nop{}
	}
	checker := cfg.BotCheck
	if checker == nil {
		checker = botcheck.Mock{}
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	return &App{
		store:         cfg.Store,
		corsOrigins:   slices.Clone(cfg.CORSOrigins),
		mediaBaseURL:  cfg.MediaBaseURL,
		payments:      cfg.Payments,
		botCheck:      checker,
		photos:        cfg.Photos,
		mail:          mailer,
		log:           logger,
		pinsEnabled:   cfg.PinsEnabled,
		postingPaused: cfg.PostingPaused,
	}, nil
}
