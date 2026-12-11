package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/relay"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx := context.Background()
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		logger.Error("load aws config failed", "err", err)
		os.Exit(1)
	}

	st, err := store.New(store.Config{
		DB:    dynamodb.NewFromConfig(awsCfg),
		Table: os.Getenv("TABLE_NAME"),
	})
	if err != nil {
		logger.Error("init store failed", "err", err)
		os.Exit(1)
	}

	mailer, err := mail.NewSES(mail.Config{
		Client:           sesv2.NewFromConfig(awsCfg),
		From:             os.Getenv("SES_FROM_EMAIL"),
		OverrideTo:       os.Getenv("MAIL_OVERRIDE_TO"),
		ConfigurationSet: os.Getenv("SES_CONFIGURATION_SET"),
	})
	if err != nil {
		logger.Error("init mail failed", "err", err)
		os.Exit(1)
	}

	proc, err := relay.New(relay.Config{
		Store:       st,
		Mail:        mailer,
		S3:          s3.NewFromConfig(awsCfg),
		Bucket:      os.Getenv("INBOUND_MAIL_BUCKET"),
		KeyPrefix:   os.Getenv("INBOUND_MAIL_PREFIX"),
		RelayDomain: os.Getenv("MAIL_RELAY_DOMAIN"),
		DevOverride: os.Getenv("MAIL_OVERRIDE_TO"),
		Logger:      logger,
	})
	if err != nil {
		logger.Error("init relay processor failed", "err", err)
		os.Exit(1)
	}

	lambda.Start(proc.HandleEvent)
}
