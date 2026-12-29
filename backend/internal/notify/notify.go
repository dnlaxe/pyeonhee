package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/sns"
)

const maxSNSSubjectLen = 99

var ErrInvalidConfig = errors.New("invalid config")

type ReportAlert struct {
	ReportID      string
	ListingKind   string
	ListingID     string
	ListingTitle  string
	ListingURL    string
	ReporterEmail string
	Message       string
}

type SpamAlert struct {
	ListingKind  string
	ListingID    string
	ListingTitle string
	ListingURL   string
	Decision     string
	Confidence   float64
	Reason       string
	Err          string
}

type Notifier interface {
	NotifyReport(ctx context.Context, alert ReportAlert) error
	NotifySpamFlag(ctx context.Context, alert SpamAlert) error
}

type SNSClient interface {
	Publish(ctx context.Context, params *sns.PublishInput, optFns ...func(*sns.Options)) (*sns.PublishOutput, error)
}

type Config struct {
	Client   SNSClient
	TopicARN string
}

type SNS struct {
	client   SNSClient
	topicARN string
}

func NewSNS(cfg Config) (*SNS, error) {
	if cfg.Client == nil {
		return nil, fmt.Errorf("%w: client is required", ErrInvalidConfig)
	}
	topicARN := strings.TrimSpace(cfg.TopicARN)
	if topicARN == "" {
		return nil, fmt.Errorf("%w: topic ARN is required", ErrInvalidConfig)
	}
	return &SNS{client: cfg.Client, topicARN: topicARN}, nil
}

func New(cfg Config) (Notifier, error) {
	if strings.TrimSpace(cfg.TopicARN) == "" {
		return Nop{}, nil
	}
	return NewSNS(cfg)
}

type Nop struct{}

func (Nop) NotifyReport(_ context.Context, _ ReportAlert) error {
	return nil
}

func (Nop) NotifySpamFlag(_ context.Context, _ SpamAlert) error {
	return nil
}

func (s SNS) NotifyReport(ctx context.Context, alert ReportAlert) error {
	subject := sanitizeSubject(fmt.Sprintf("Pyeonhee report: %s %s", alert.ListingKind, alert.ListingID))
	body := fmt.Sprintf(
		"New listing report on Pyeonhee\n\nReport ID: %s\nListing: %s (%s)\nTitle: %s\nLink: %s\nReporter: %s\n\nMessage:\n%s\n",
		alert.ReportID, alert.ListingKind, alert.ListingID, alert.ListingTitle, alert.ListingURL, alert.ReporterEmail, alert.Message,
	)
	_, err := s.client.Publish(ctx, &sns.PublishInput{
		TopicArn: new(s.topicARN),
		Subject:  new(subject),
		Message:  new(body),
	})
	if err != nil {
		return fmt.Errorf("publish report alert: %w", err)
	}
	return nil
}

func (s SNS) NotifySpamFlag(ctx context.Context, alert SpamAlert) error {
	subject := sanitizeSubject(fmt.Sprintf("Pyeonhee spam %s: %s %s", alert.Decision, alert.ListingKind, alert.ListingID))
	body := fmt.Sprintf(
		"Spam check flag on Pyeonhee\n\nListing: %s (%s)\nTitle: %s\nLink: %s\nDecision: %s\nConfidence: %.2f\nReason: %s\n",
		alert.ListingKind, alert.ListingID, alert.ListingTitle, alert.ListingURL, alert.Decision, alert.Confidence, alert.Reason,
	)
	if alert.Err != "" {
		body += fmt.Sprintf("\nError: %s\n", alert.Err)
	}
	_, err := s.client.Publish(ctx, &sns.PublishInput{
		TopicArn: new(s.topicARN),
		Subject:  new(subject),
		Message:  new(body),
	})
	if err != nil {
		return fmt.Errorf("publish spam alert: %w", err)
	}
	return nil
}

func sanitizeSubject(raw string) string {
	var b strings.Builder
	b.Grow(min(len(raw), maxSNSSubjectLen))
	prevSpace := false
	for i := range len(raw) {
		c := raw[i]
		if c > 0x20 && c <= 0x7e {
			b.WriteByte(c)
			prevSpace = false
		} else if !prevSpace && b.Len() > 0 {
			b.WriteByte(' ')
			prevSpace = true
		}
		if b.Len() >= maxSNSSubjectLen {
			break
		}
	}
	return strings.TrimSpace(b.String())
}
