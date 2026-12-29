package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/notify"
	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/spamcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

var ErrInvalidConfig = errors.New("invalid config")

var _ Store = (*store.Store)(nil)

type ListingReader interface {
	ListPublishedListings(ctx context.Context) (store.PublishedListings, error)
	GetWork(ctx context.Context, id string) (store.WorkItem, error)
	GetForSale(ctx context.Context, id string) (store.ForSaleItem, error)
	GetService(ctx context.Context, id string) (store.ServiceItem, error)
}

type ListingWriter interface {
	PutWork(ctx context.Context, item store.WorkItem) error
	PutForSale(ctx context.Context, item store.ForSaleItem) error
	PutService(ctx context.Context, item store.ServiceItem) error
	PutReport(ctx context.Context, item store.ReportItem) error
	PutRelay(ctx context.Context, item store.RelayItem) error
}

type ListingLifecycle interface {
	SetOrder(ctx context.Context, pk, prevOrderID, orderID string, amount int64) error
	Publish(ctx context.Context, pk, orderID, paymentKey string, p store.PublishParams) error
	PublishFree(ctx context.Context, pk string, p store.PublishParams) error
	Remove(ctx context.Context, pk, manageTokenHash, removedAt string, ttl int64) error
}

type Store interface {
	ListingReader
	ListingWriter
	ListingLifecycle
}

type Config struct {
	Store           Store
	Payments        payment.Provider
	BotCheck        botcheck.Checker
	SpamCheck       spamcheck.Checker
	Photos          PhotoStore
	Mail            mail.Sender
	Notifier        notify.Notifier
	Logger          *slog.Logger
	CORSOrigins     []string
	SiteURL         string
	MailRelayDomain string
	PinsEnabled     bool
	PostingPaused   bool
}

type App struct {
	store           Store
	corsOrigins     []string
	siteURL         string
	mailRelayDomain string
	payments        payment.Provider
	botCheck        botcheck.Checker
	spamCheck       spamcheck.Checker
	photos          PhotoStore
	mail            mail.Sender
	notifier        notify.Notifier
	log             *slog.Logger
	pinsEnabled     bool
	postingPaused   bool
}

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
	notifier := cfg.Notifier
	if notifier == nil {
		notifier = notify.Nop{}
	}
	checker := cfg.BotCheck
	if checker == nil {
		checker = botcheck.Mock{}
	}
	spam := cfg.SpamCheck
	if spam == nil {
		spam = spamcheck.Nop{}
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	return &App{
		store:           cfg.Store,
		corsOrigins:     slices.Clone(cfg.CORSOrigins),
		siteURL:         cfg.SiteURL,
		mailRelayDomain: strings.ToLower(strings.TrimSpace(cfg.MailRelayDomain)),
		payments:        cfg.Payments,
		botCheck:        checker,
		spamCheck:       spam,
		photos:          cfg.Photos,
		mail:            mailer,
		notifier:        notifier,
		log:             logger,
		pinsEnabled:     cfg.PinsEnabled,
		postingPaused:   cfg.PostingPaused,
	}, nil
}
