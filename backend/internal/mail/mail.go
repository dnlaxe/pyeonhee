package mail

import (
	"context"
	"errors"
	"fmt"
	"log"
	netmail "net/mail"
	"strings"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"
)

const senderName = "Pyeonhee"

var (
	ErrNotConfigured  = errors.New("mail not configured")
	ErrMissingAddress = errors.New("missing contact address")
)

type Sender interface {
	SendPublished(ctx context.Context, to, title, link, manageLink string) error
	SendContact(ctx context.Context, to, reply, title, link, message string) error
}

type SESClient interface {
	SendEmail(ctx context.Context, params *ses.SendEmailInput, optFns ...func(*ses.Options)) (*ses.SendEmailOutput, error)
}

type SES struct {
	client SESClient
	from   string
}

func NewSES(client SESClient, from string) SES {
	return SES{client: client, from: formatFrom(from)}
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

func New(ctx context.Context, from string) (Sender, error) {
	from = strings.TrimSpace(from)
	if from == "" {
		return Nop{}, nil
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return NewSES(ses.NewFromConfig(cfg), from), nil
}

type Nop struct{}

func (Nop) SendPublished(_ context.Context, to, title, link, manageLink string) error {
	if manageLink != "" {
		log.Printf("mail.Nop SendPublished to=%s title=%q link=%s manage=%s", to, title, link, manageLink)
	}
	return nil
}

func (Nop) SendContact(ctx context.Context, to, reply, title, link, message string) error {
	return ErrNotConfigured
}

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
