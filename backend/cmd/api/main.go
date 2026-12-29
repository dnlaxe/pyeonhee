package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/awslabs/aws-lambda-go-api-proxy/httpadapter"

	"github.com/dnlaxe/pyeonhee/backend/internal/app"
	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/config"
	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/notify"
	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/spamcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load("")
	if err != nil {
		logger.Error("load config failed", "err", err)
		os.Exit(1)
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

	spamCheck, err := spamcheck.New(spamcheck.Config{
		Provider: cfg.SpamCheckProvider,
		Client:   bedrockruntime.NewFromConfig(awsCfg),
		ModelID:  cfg.SpamCheckModelID,
		Timeout:  time.Duration(cfg.SpamCheckTimeoutMS) * time.Millisecond,
	})
	if err != nil {
		logger.Error("init spam check failed", "err", err)
		os.Exit(1)
	}

	payments, err := payment.New(payment.Config{Provider: cfg.PaymentProvider})
	if err != nil {
		logger.Error("init payment failed", "err", err)
		os.Exit(1)
	}

	mailer, err := mail.New(mail.Config{
		Client:           sesv2.NewFromConfig(awsCfg),
		From:             cfg.SESFromEmail,
		OverrideTo:       cfg.MailOverrideTo,
		ConfigurationSet: cfg.SESConfigurationSet,
	})
	if err != nil {
		logger.Error("init mail failed", "err", err)
		os.Exit(1)
	}

	notifier, err := notify.New(notify.Config{
		Client:   sns.NewFromConfig(awsCfg),
		TopicARN: cfg.AlertsTopicARN,
	})
	if err != nil {
		logger.Error("init notify failed", "err", err)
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
		Store:           st,
		Payments:        payments,
		BotCheck:        botCheck,
		SpamCheck:       spamCheck,
		Photos:          photos,
		Mail:            mailer,
		Notifier:        notifier,
		Logger:          logger,
		SiteURL:         cfg.SiteURL,
		MailRelayDomain: cfg.MailRelayDomain,
		PinsEnabled:     cfg.PinsEnabled,
		PostingPaused:   !cfg.PostingEnabled,
	})
	if err != nil {
		logger.Error("init app failed", "err", err)
		os.Exit(1)
	}

	r := a.NewRouter()
	adapter := httpadapter.NewV2(r)
	lambda.Start(adapter.ProxyWithContext)
}
