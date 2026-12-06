package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ses"

	"github.com/dnlaxe/pyeonhee/backend/internal/app"
	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/config"
	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))

	fs := flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	configPath := fs.String("config", "config.local.yaml", "path to config file")
	port := fs.String("port", "", "HTTP listen port")
	table := fs.String("table-name", "", "DynamoDB table name")
	if err := fs.Parse(os.Args[1:]); err != nil {
		logger.Error("parse flags failed", "err", err)
		os.Exit(1)
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Error("load config failed", "err", err)
		os.Exit(1)
	}

	if *port != "" {
		cfg.Port = *port
	}
	if *table != "" {
		cfg.TableName = *table
	}

	ctx := context.Background()
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		logger.Error("load aws config failed", "err", err)
		os.Exit(1)
	}

	st, err := store.New(store.Config{
		DB:    dynamodb.NewFromConfig(awsCfg),
		Table: cfg.TableName,
	})
	if err != nil {
		logger.Error("init store failed", "err", err)
		os.Exit(1)
	}

	botCheck, err := botcheck.New(botcheck.Config{
		Provider:     cfg.BotCheckProvider,
		MockPassword: cfg.MockBotCheckPassword,
	})
	if err != nil {
		logger.Error("init bot check failed", "err", err)
		os.Exit(1)
	}

	payments, err := payment.New(payment.Config{Provider: cfg.PaymentProvider})
	if err != nil {
		logger.Error("init payment failed", "err", err)
		os.Exit(1)
	}

	mailer, err := mail.New(mail.Config{
		Client: ses.NewFromConfig(awsCfg),
		From:   cfg.SESFromEmail,
	})
	if err != nil {
		logger.Error("init mail failed", "err", err)
		os.Exit(1)
	}

	var photos app.PhotoStore
	if cfg.UploadsBucket != "" {
		photos, err = photo.NewFromAWSConfig(awsCfg, cfg.UploadsBucket)
		if err != nil {
			logger.Error("init photo store failed", "err", err)
			os.Exit(1)
		}
	}

	a, err := app.New(app.Config{
		Store:         st,
		Payments:      payments,
		BotCheck:      botCheck,
		Photos:        photos,
		Mail:          mailer,
		Logger:        logger,
		CORSOrigins:   cfg.CORSOrigins,
		MediaBaseURL:  cfg.MediaBaseURL,
		PinsEnabled:   cfg.PinsEnabled,
		PostingPaused: !cfg.PostingEnabled,
	})
	if err != nil {
		logger.Error("init app failed", "err", err)
		os.Exit(1)
	}

	r := a.NewRouter()

	addr := ":" + cfg.Port
	logger.Info("local API listening", "url", "http://localhost"+addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}
}
