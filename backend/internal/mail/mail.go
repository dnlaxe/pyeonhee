/*
Package mail sends transactional listing emails through AWS SES.

Use [New] to select an SES-backed [Sender] or a silent [Nop] fallback when
no sender address is configured, or call [NewSES] directly for a concrete
[*SES] client. This package never logs directly; all failures are returned.
*/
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

const senderName = "Pyeonhee"

// Sentinel errors returned by [New], [NewSES], and [Sender] implementations.
var (
	ErrInvalidConfig  = errors.New("invalid config")
	ErrNotConfigured  = errors.New("mail not configured")
	ErrMissingAddress = errors.New("missing contact address")
)

// Sender delivers transactional emails for published listings and user
// contact inquiries.
type Sender interface {
	// SendPublished notifies the poster that their listing is live. A blank
	// manageLink omits the takedown section; a blank recipient is a no-op.
	SendPublished(ctx context.Context, to, title, link, manageLink string) error

	// SendContact forwards an inquiry to the listing poster with Reply-To set
	// to reply. Returns [ErrNotConfigured] when mail is disabled or
	// [ErrMissingAddress] when either address is empty.
	SendContact(ctx context.Context, to, reply, title, link, message string) error
}

// SESClient is the minimal AWS SES subset required by [SES].
type SESClient interface {
	SendEmail(ctx context.Context, params *ses.SendEmailInput, optFns ...func(*ses.Options)) (*ses.SendEmailOutput, error)
}

// Config configures [New] and [NewSES].
// When passed to [New], an empty From returns [Nop]; otherwise both Client and
// From are required.
type Config struct {
	// Required when From is non-empty: AWS SES client.
	Client SESClient

	// Required for [NewSES]; optional for [New] (blank selects [Nop]).
	From string
}

// SES sends plain-text emails via AWS SES.
type SES struct {
	client SESClient
	from   string
}

// NewSES validates cfg and returns a concrete [*SES] sender. It returns
// [ErrInvalidConfig] when cfg.Client is nil or cfg.From is blank.
func NewSES(cfg Config) (*SES, error) {
	if cfg.Client == nil {
		return nil, fmt.Errorf("%w: client is required", ErrInvalidConfig)
	}
	from := formatFrom(cfg.From)
	if from == "" {
		return nil, fmt.Errorf("%w: from address is required", ErrInvalidConfig)
	}
	return &SES{client: cfg.Client, from: from}, nil
}

// New returns [Nop] when cfg.From is blank and otherwise delegates to [NewSES].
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

// Nop is a disabled [Sender] used when SES is not configured.
type Nop struct{}

// SendPublished is a silent no-op.
func (Nop) SendPublished(_ context.Context, _, _, _, _ string) error {
	return nil
}

// SendContact always returns [ErrNotConfigured].
func (Nop) SendContact(ctx context.Context, to, reply, title, link, message string) error {
	return ErrNotConfigured
}

// SendPublished sends a publication confirmation email via SES. Empty to is a
// no-op; SES failures are wrapped with %w.
func (s SES) SendPublished(ctx context.Context, to, title, link, manageLink string) error {
	if to == "" {
		return nil
	}
	subject := "Your post is published"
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

// SendContact forwards message from replyTo to to via SES. It returns
// [ErrMissingAddress] if to or replyTo is empty, and wraps SES errors with %w.
func (s SES) SendContact(ctx context.Context, to, replyTo, title, link, message string) error {
	if to == "" || replyTo == "" {
		return ErrMissingAddress
	}
	subject := fmt.Sprintf("Message about: %s", title)
	body := fmt.Sprintf("Someone messaged you on Pyeonhee about: \n%s\n\nFrom: %s\n\n%s\n", link, replyTo, message)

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
