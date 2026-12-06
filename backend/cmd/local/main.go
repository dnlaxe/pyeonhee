package main

import (
	"context"
	"flag"
	"log"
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
	fs := flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	configPath := fs.String("config", "config.local.yaml", "path to config file")
	port := fs.String("port", "", "HTTP listen port")
	table := fs.String("table-name", "", "DynamoDB table name")
	if err := fs.Parse(os.Args[1:]); err != nil {
		log.Fatal(err)
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatal(err)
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
		log.Fatalf("load aws config: %v", err)
	}

	st, err := store.New(store.Config{
		DB:    dynamodb.NewFromConfig(awsCfg),
		Table: cfg.TableName,
	})
	if err != nil {
		log.Fatalf("init store: %v", err)
	}

	botCheck, err := botcheck.New(botcheck.Config{
		Provider:     cfg.BotCheckProvider,
		MockPassword: cfg.MockBotCheckPassword,
	})
	if err != nil {
		log.Fatalf("init bot check: %v", err)
	}

	payments, err := payment.New(payment.Config{Provider: cfg.PaymentProvider})
	if err != nil {
		log.Fatalf("init payment: %v", err)
	}

	mailer, err := mail.New(mail.Config{
		Client: ses.NewFromConfig(awsCfg),
		From:   cfg.SESFromEmail,
	})
	if err != nil {
		log.Fatalf("init mail: %v", err)
	}

	var photos app.PhotoStore
	if cfg.UploadsBucket != "" {
		photos, err = photo.NewFromAWSConfig(awsCfg, cfg.UploadsBucket)
		if err != nil {
			log.Fatalf("init photo store: %v", err)
		}
	}

	a, err := app.New(app.Config{
		Store:         st,
		Payments:      payments,
		BotCheck:      botCheck,
		Photos:        photos,
		Mail:          mailer,
		CORSOrigins:   cfg.CORSOrigins,
		MediaBaseURL:  cfg.MediaBaseURL,
		PinsEnabled:   cfg.PinsEnabled,
		PostingPaused: !cfg.PostingEnabled,
	})
	if err != nil {
		log.Fatalf("init app: %v", err)
	}

	r := a.NewRouter()

	addr := ":" + cfg.Port
	log.Printf("local API listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, r))
}
