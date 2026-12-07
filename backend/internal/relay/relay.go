package relay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	netmail "net/mail"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

var ErrInvalidConfig = errors.New("invalid config")

type Store interface {
	ClaimRelay(ctx context.Context, token, posterEmail, repliedAt string, now int64) (store.RelayItem, error)
}

type Mailer interface {
	SendRelayReply(ctx context.Context, to, replyTo, title, link, message string) error
}

type S3Client interface {
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

type Config struct {
	Store       Store
	Mail        Mailer
	S3          S3Client
	Bucket      string
	KeyPrefix   string
	RelayDomain string
	DevOverride string
	Logger      *slog.Logger
	Now         func() time.Time
}

type Processor struct {
	store       Store
	mail        Mailer
	s3          S3Client
	bucket      string
	keyPrefix   string
	relayDomain string
	devOverride string
	log         *slog.Logger
	now         func() time.Time
}

func New(cfg Config) (*Processor, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: store is required", ErrInvalidConfig)
	}
	if cfg.Mail == nil {
		return nil, fmt.Errorf("%w: mail sender is required", ErrInvalidConfig)
	}
	if cfg.S3 == nil {
		return nil, fmt.Errorf("%w: s3 client is required", ErrInvalidConfig)
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, fmt.Errorf("%w: bucket is required", ErrInvalidConfig)
	}
	domain := strings.ToLower(strings.TrimSpace(cfg.RelayDomain))
	if domain == "" {
		return nil, fmt.Errorf("%w: relay domain is required", ErrInvalidConfig)
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Processor{
		store:       cfg.Store,
		mail:        cfg.Mail,
		s3:          cfg.S3,
		bucket:      bucket,
		keyPrefix:   strings.TrimSpace(cfg.KeyPrefix),
		relayDomain: domain,
		devOverride: strings.ToLower(strings.TrimSpace(cfg.DevOverride)),
		log:         logger,
		now:         nowFn,
	}, nil
}

func (p *Processor) HandleEvent(ctx context.Context, ev events.SimpleEmailEvent) error {
	for _, rec := range ev.Records {
		if err := p.handleRecord(ctx, rec.SES); err != nil {
			return err
		}
	}
	return nil
}

func (p *Processor) handleRecord(ctx context.Context, sesEv events.SimpleEmailService) error {
	key := p.keyPrefix + sesEv.Mail.MessageID

	if strings.EqualFold(sesEv.Receipt.SpamVerdict.Status, "FAIL") ||
		strings.EqualFold(sesEv.Receipt.VirusVerdict.Status, "FAIL") {
		p.log.WarnContext(ctx, "dropping inbound mail failing spam/virus check", "message_id", sesEv.Mail.MessageID)
		p.deleteObject(ctx, key)
		return nil
	}
	if isAutomatedOrBounce(sesEv.Mail) {
		p.log.InfoContext(ctx, "dropping automated/bounce inbound mail", "message_id", sesEv.Mail.MessageID)
		p.deleteObject(ctx, key)
		return nil
	}

	token, ok := p.findRelayToken(sesEv.Receipt.Recipients)
	if !ok {
		p.log.InfoContext(ctx, "dropping inbound mail without matching relay recipient", "message_id", sesEv.Mail.MessageID)
		p.deleteObject(ctx, key)
		return nil
	}

	replier := extractSenderEmail(sesEv.Mail)
	if replier == "" {
		p.log.InfoContext(ctx, "dropping inbound mail without valid sender", "message_id", sesEv.Mail.MessageID)
		p.deleteObject(ctx, key)
		return nil
	}

	obj, err := p.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: new(p.bucket),
		Key:    new(key),
	})
	if err != nil {
		return fmt.Errorf("get inbound mail %s: %w", key, err)
	}
	body, parseErr := ExtractPlainText(obj.Body)
	_ = obj.Body.Close()
	if parseErr != nil {
		p.log.WarnContext(ctx, "dropping unreadable inbound mail", "message_id", sesEv.Mail.MessageID, "err", parseErr)
		p.deleteObject(ctx, key)
		return nil
	}
	if body == "" {
		p.log.InfoContext(ctx, "dropping empty inbound mail", "message_id", sesEv.Mail.MessageID)
		p.deleteObject(ctx, key)
		return nil
	}

	claimPoster := replier
	if p.devOverride != "" && strings.EqualFold(replier, p.devOverride) {
		claimPoster = ""
	}

	now := p.now().UTC()
	item, err := p.store.ClaimRelay(ctx, token, claimPoster, now.Format(time.RFC3339), now.Unix())
	if errors.Is(err, store.ErrRelayUnavailable) {
		p.log.InfoContext(ctx, "dropping reply for unavailable relay", "message_id", sesEv.Mail.MessageID)
		p.deleteObject(ctx, key)
		return nil
	}
	if err != nil {
		return fmt.Errorf("claim relay: %w", err)
	}

	if err := p.mail.SendRelayReply(ctx, item.SenderEmail, item.PosterEmail, item.ListingTitle, item.ListingURL, body); err != nil {
		return fmt.Errorf("forward relay reply: %w", err)
	}

	p.deleteObject(ctx, key)
	return nil
}

func (p *Processor) findRelayToken(recipients []string) (string, bool) {
	for _, rcpt := range recipients {
		if token, ok := mail.ParseRelayToken(rcpt, p.relayDomain); ok {
			return token, true
		}
	}
	return "", false
}

func (p *Processor) deleteObject(ctx context.Context, key string) {
	if _, err := p.s3.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: new(p.bucket),
		Key:    new(key),
	}); err != nil {
		p.log.WarnContext(ctx, "delete inbound mail failed", "key", key, "err", err)
	}
}

func isAutomatedOrBounce(msg events.SimpleEmailMessage) bool {
	src := strings.TrimSpace(msg.Source)
	if src == "" || src == "<>" {
		return true
	}
	for _, h := range msg.Headers {
		val := strings.ToLower(strings.TrimSpace(h.Value))
		switch {
		case strings.EqualFold(h.Name, "Auto-Submitted") && val != "" && val != "no":
			return true
		case strings.EqualFold(h.Name, "Precedence") && (val == "bulk" || val == "junk" || val == "list" || val == "auto_reply"):
			return true
		case strings.EqualFold(h.Name, "X-Auto-Response-Suppress") && val != "":
			return true
		}
	}
	return false
}

func extractSenderEmail(msg events.SimpleEmailMessage) string {
	for _, raw := range msg.CommonHeaders.From {
		if addr, err := netmail.ParseAddress(strings.TrimSpace(raw)); err == nil && addr.Address != "" {
			return strings.ToLower(addr.Address)
		}
	}
	if addr, err := netmail.ParseAddress(strings.TrimSpace(msg.Source)); err == nil && addr.Address != "" {
		return strings.ToLower(addr.Address)
	}
	return ""
}
