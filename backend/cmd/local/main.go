package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sns"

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

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))

	fs := flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	configPath := fs.String("config", "config.local.yaml", "path to config file")
	port := fs.String("port", "", "HTTP listen port")
	table := fs.String("table-name", "", "DynamoDB table name")
	_ = fs.Parse(os.Args[1:])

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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
		CORSOrigins:     cfg.CORSOrigins,
		SiteURL:         cfg.SiteURL,
		MailRelayDomain: cfg.MailRelayDomain,
		PinsEnabled:     cfg.PinsEnabled,
		PostingPaused:   !cfg.PostingEnabled,
	})
	if err != nil {
		logger.Error("init app failed", "err", err)
		os.Exit(1)
	}

	addr := ":" + cfg.Port
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Error("listen failed", "addr", addr, "err", err)
		os.Exit(1)
	}

	srv := newServer(addr, a.NewRouter())
	logger.Info("local API listening", "url", "http://localhost"+addr)
	if err := runServer(ctx, srv, ln, logger); err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}
}

func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func runServer(ctx context.Context, srv *http.Server, ln net.Listener, logger *slog.Logger) error {
	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutting down local API")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown server: %w", err)
		}
		return <-errCh
	}
}
