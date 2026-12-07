package mail

import (
	"context"
	"errors"
	"fmt"
	netmail "net/mail"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"
)

const (
	senderName       = "Pyeonhee"
	RelayLocalPrefix = "reply+"
)

var (
	ErrInvalidConfig  = errors.New("invalid config")
	ErrNotConfigured  = errors.New("mail not configured")
	ErrMissingAddress = errors.New("missing contact address")
)

type Sender interface {
	SendPublished(ctx context.Context, to, title, link, manageLink string) error
	SendContact(ctx context.Context, to, reply, title, link, message string) error
	SendRelayReply(ctx context.Context, to, replyTo, title, link, message string) error
}

type SESClient interface {
	SendEmail(ctx context.Context, params *ses.SendEmailInput, optFns ...func(*ses.Options)) (*ses.SendEmailOutput, error)
}

type Config struct {
	Client     SESClient
	From       string
	OverrideTo string
}

type SES struct {
	client     SESClient
	from       string
	overrideTo string
}

func NewSES(cfg Config) (*SES, error) {
	if cfg.Client == nil {
		return nil, fmt.Errorf("%w: client is required", ErrInvalidConfig)
	}
	from := formatFrom(cfg.From)
	if from == "" {
		return nil, fmt.Errorf("%w: from address is required", ErrInvalidConfig)
	}
	var overrideTo string
	if raw := strings.TrimSpace(cfg.OverrideTo); raw != "" {
		addr, err := netmail.ParseAddress(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid override_to address: %w", ErrInvalidConfig, err)
		}
		overrideTo = addr.Address
	}
	return &SES{client: cfg.Client, from: from, overrideTo: overrideTo}, nil
}

func New(cfg Config) (Sender, error) {
	if strings.TrimSpace(cfg.From) == "" {
		return Nop{}, nil
	}
	return NewSES(cfg)
}

func formatFrom(from string) string {
	from = strings.TrimSpace(from)
	if from == "" {
		return ""
	}
	addr, err := netmail.ParseAddress(from)
	if err != nil {
		return from
	}
	if addr.Name == "" {
		addr.Name = senderName
	}
	return addr.String()
}

type Nop struct{}

func (Nop) SendPublished(_ context.Context, _, _, _, _ string) error {
	return nil
}

func (Nop) SendContact(ctx context.Context, to, reply, title, link, message string) error {
	return ErrNotConfigured
}

func (Nop) SendRelayReply(_ context.Context, _, _, _, _, _ string) error {
	return ErrNotConfigured
}

func RelayAddress(token, domain string) string {
	return RelayLocalPrefix + strings.ToLower(strings.TrimSpace(token)) + "@" + strings.ToLower(strings.TrimSpace(domain))
}

func ParseRelayToken(addr, domain string) (string, bool) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return "", false
	}
	parsed, err := netmail.ParseAddress(strings.TrimSpace(addr))
	if err != nil {
		return "", false
	}
	local, host, ok := strings.Cut(strings.ToLower(parsed.Address), "@")
	if !ok || host != domain {
		return "", false
	}
	token, ok := strings.CutPrefix(local, RelayLocalPrefix)
	if !ok || token == "" {
		return "", false
	}
	return token, true
}

func (s SES) resolveTarget(to, subject string) (string, string) {
	if s.overrideTo != "" {
		return s.overrideTo, fmt.Sprintf("[DEV -> %s] %s", to, subject)
	}
	return to, subject
}

func (s SES) SendPublished(ctx context.Context, to, title, link, manageLink string) error {
	if to == "" {
		return nil
	}
	subject := "Your post is published"
	to, subject = s.resolveTarget(to, subject)
	body := fmt.Sprintf("%s is live.\n\n%s\n", title, link)
	if manageLink != "" {
		body += fmt.Sprintf("\nNeed to take this post down later? Use your private link (keep it to yourself — anyone with it can remove your post):\n%s\n", manageLink)
	}

	_, err := s.client.SendEmail(ctx, &ses.SendEmailInput{
		Source: new(s.from),
		Destination: &types.Destination{
			ToAddresses: []string{to},
		},
		Message: &types.Message{
			Subject: &types.Content{Data: new(subject)},
			Body: &types.Body{
				Text: &types.Content{Data: new(body)},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("send published email: %w", err)
	}
	return nil
}

func (s SES) SendContact(ctx context.Context, to, replyTo, title, link, message string) error {
	if to == "" || replyTo == "" {
		return ErrMissingAddress
	}
	subject := fmt.Sprintf("Message about: %s", title)
	to, subject = s.resolveTarget(to, subject)
	body := fmt.Sprintf(
		"Someone messaged you on Pyeonhee about:\n%s\n\n%s\n\nReply directly to this email to respond once — your email address will be shared with them when you reply, and any further messages will go directly between you two.\n",
		link, message,
	)

	_, err := s.client.SendEmail(ctx, &ses.SendEmailInput{
		Source: new(s.from),
		Destination: &types.Destination{
			ToAddresses: []string{to},
		},
		ReplyToAddresses: []string{replyTo},
		Message: &types.Message{
			Subject: &types.Content{Data: new(subject)},
			Body: &types.Body{
				Text: &types.Content{Data: new(body)},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("send contact email: %w", err)
	}
	return nil
}

func (s SES) SendRelayReply(ctx context.Context, to, replyTo, title, link, message string) error {
	if to == "" || replyTo == "" {
		return ErrMissingAddress
	}
	subject := fmt.Sprintf("Reply about: %s", title)
	to, subject = s.resolveTarget(to, subject)
	body := fmt.Sprintf(
		"The poster replied to your message on Pyeonhee about:\n%s\n\nFrom: %s\n\n%s\n\nReply directly to this email to continue the conversation — future emails go straight between you two, not through Pyeonhee.\n",
		link, replyTo, message,
	)

	_, err := s.client.SendEmail(ctx, &ses.SendEmailInput{
		Source: new(s.from),
		Destination: &types.Destination{
			ToAddresses: []string{to},
		},
		ReplyToAddresses: []string{replyTo},
		Message: &types.Message{
			Subject: &types.Content{Data: new(subject)},
			Body: &types.Body{
				Text: &types.Content{Data: new(body)},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("send relay reply email: %w", err)
	}
	return nil
}
