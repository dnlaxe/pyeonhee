package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/config"
	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

var ErrInvalidConfig = errors.New("invalid config")

type Store interface {
	ListPublishedListings(ctx context.Context) (store.PublishedListings, error)

	GetJob(ctx context.Context, id string) (store.JobItem, error)
	PutJob(ctx context.Context, item store.JobItem) error

	GetMarket(ctx context.Context, id string) (store.MarketItem, error)
	PutMarket(ctx context.Context, item store.MarketItem) error

	GetService(ctx context.Context, id string) (store.ServiceItem, error)
	PutService(ctx context.Context, item store.ServiceItem) error

	PutReport(ctx context.Context, item store.ReportItem) error

	SetOrder(ctx context.Context, pk, prevOrderID, orderID string, amount int64) error
	Publish(ctx context.Context, pk, orderID, paymentKey string, p store.PublishParams) error
	PublishFree(ctx context.Context, pk string, p store.PublishParams) error
	Remove(ctx context.Context, pk, manageTokenHash, removedAt string, ttl int64) error
}

type App struct {
	Store           Store
	CORSOrigins     []string
	MediaBaseURL    string
	Payments        payment.Provider
	BotCheck        botcheck.Checker
	Photos          PhotoStore
	Mail            mail.Sender
	PinsEnabled     bool
	PostingDisabled bool
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	if cfg.TableName == "" {
		return nil, fmt.Errorf("%w: table name is required", ErrInvalidConfig)
	}

	st, err := store.NewFromAWS(ctx, cfg.TableName)
	if err != nil {
		return nil, fmt.Errorf("init store: %w", err)
	}

	botCheck, err := botcheck.New(cfg.BotCheckProvider, cfg.MockBotCheckPassword)
	if err != nil {
		return nil, fmt.Errorf("init bot check: %w", err)
	}

	payments, err := payment.New(cfg.PaymentProvider)
	if err != nil {
		return nil, fmt.Errorf("init payment: %w", err)
	}

	mailer, err := mail.New(ctx, cfg.SESFromEmail)
	if err != nil {
		return nil, fmt.Errorf("init mail: %w", err)
	}

	var photos PhotoStore
	if cfg.UploadsBucket != "" {
		photos, err = photo.NewFromAWS(ctx, cfg.UploadsBucket)
		if err != nil {
			return nil, fmt.Errorf("init photo store: %w", err)
		}
	}

	return &App{
		Store:           st,
		CORSOrigins:     cfg.CORSOrigins,
		MediaBaseURL:    cfg.MediaBaseURL,
		Payments:        payments,
		BotCheck:        botCheck,
		Photos:          photos,
		Mail:            mailer,
		PinsEnabled:     cfg.PinsEnabled,
		PostingDisabled: !cfg.PostingEnabled,
	}, nil
}
