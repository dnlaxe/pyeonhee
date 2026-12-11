package mail

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

type fakeSES struct {
	in  *sesv2.SendEmailInput
	err error
}

func (f *fakeSES) SendEmail(_ context.Context, params *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	f.in = params
	if f.err != nil {
		return nil, f.err
	}
	return &sesv2.SendEmailOutput{}, nil
}

func mustNewSES(t *testing.T, client SESClient, from string) *SES {
	t.Helper()
	s, err := NewSES(Config{Client: client, From: from})
	if err != nil {
		t.Fatalf("NewSES() unexpected error: %v", err)
	}
	return s
}

func TestNewSES(t *testing.T) {
	t.Parallel()
	fake := &fakeSES{}
	tests := []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{"missing client", Config{From: "noreply@example.com"}, ErrInvalidConfig},
		{"empty from", Config{Client: fake}, ErrInvalidConfig},
		{"whitespace from", Config{Client: fake, From: "   "}, ErrInvalidConfig},
		{"invalid overrideTo", Config{Client: fake, From: "noreply@example.com", OverrideTo: "not-an-email"}, ErrInvalidConfig},
		{"valid", Config{Client: fake, From: "noreply@example.com"}, nil},
		{"valid with overrideTo", Config{Client: fake, From: "noreply@example.com", OverrideTo: " dev@example.com "}, nil},
		{"valid with configurationSet", Config{Client: fake, From: "noreply@example.com", ConfigurationSet: " pyeonhee-mail "}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewSES(tt.cfg)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewSES() err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewEmptyFromReturnsNop(t *testing.T) {
	t.Parallel()
	for _, from := range []string{"", "   "} {
		t.Run(from, func(t *testing.T) {
			t.Parallel()
			sender, err := New(Config{From: from})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if _, ok := sender.(Nop); !ok {
				t.Fatalf("sender = %T, want mail.Nop", sender)
			}
		})
	}

	t.Run("non-empty from with client returns SES", func(t *testing.T) {
		t.Parallel()
		sender, err := New(Config{Client: &fakeSES{}, From: "noreply@example.com"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, ok := sender.(*SES); !ok {
			t.Fatalf("sender = %T, want *mail.SES", sender)
		}
	})

	t.Run("non-empty from without client returns ErrInvalidConfig", func(t *testing.T) {
		t.Parallel()
		if _, err := New(Config{From: "noreply@example.com"}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want %v", err, ErrInvalidConfig)
		}
	})
}

func TestNop(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	var n Nop
	if err := n.SendPublished(t.Context(), "a@example.com", "Title", "https://example.com", "https://example.com/manage/job/1?token=secret"); err != nil {
		t.Fatalf("SendPublished err = %v, want nil", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("Nop.SendPublished logged %q, want no log output", buf.String())
	}
	if err := n.SendContact(t.Context(), "a@example.com", "b@example.com", "Title", "https://example.com", "hi"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("SendContact err = %v, want %v", err, ErrNotConfigured)
	}
	if err := n.SendRelayReply(t.Context(), "a@example.com", "b@example.com", "Title", "https://example.com", "hi"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("SendRelayReply err = %v, want %v", err, ErrNotConfigured)
	}
}

func TestSESSendPublished(t *testing.T) {
	t.Parallel()
	t.Run("sends published email", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s := mustNewSES(t, fake, "noreply@example.com")

		manageURL := "https://example.com/manage/job/1?token=secret123"
		err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/work/1", manageURL)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in == nil {
			t.Fatal("expected SendEmail to be called")
		}
		const wantSource = `"Pyeonhee" <noreply@example.com>`
		if got := aws.ToString(fake.in.FromEmailAddress); got != wantSource {
			t.Fatalf("FromEmailAddress = %q, want %q", got, wantSource)
		}
		if fake.in.ConfigurationSetName != nil {
			t.Fatalf("ConfigurationSetName = %q, want nil", aws.ToString(fake.in.ConfigurationSetName))
		}
		if len(fake.in.Destination.ToAddresses) != 1 || fake.in.Destination.ToAddresses[0] != "poster@example.com" {
			t.Fatalf("ToAddresses = %+v", fake.in.Destination.ToAddresses)
		}
		if len(fake.in.ReplyToAddresses) != 0 {
			t.Fatalf("ReplyToAddresses = %+v, want empty", fake.in.ReplyToAddresses)
		}
		if got := aws.ToString(fake.in.Content.Simple.Subject.Data); got != "Your post is published" {
			t.Fatalf("Subject = %q", got)
		}
		body := aws.ToString(fake.in.Content.Simple.Body.Text.Data)
		if !strings.Contains(body, "Go Engineer") ||
			!strings.Contains(body, "https://example.com/work/1") ||
			!strings.Contains(body, manageURL) {
			t.Fatalf("Body = %q", body)
		}
	})

	t.Run("empty manageLink omits takedown section", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s := mustNewSES(t, fake, "noreply@example.com")

		if err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/work/1", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		body := aws.ToString(fake.in.Content.Simple.Body.Text.Data)
		if strings.Contains(body, "take") || strings.Contains(body, "manage") {
			t.Fatalf("unexpected takedown section in body = %q", body)
		}
	})

	t.Run("empty recipient skips send", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s := mustNewSES(t, fake, "noreply@example.com")

		if err := s.SendPublished(t.Context(), "", "Go Engineer", "https://example.com/work/1", "https://example.com/manage/job/1?token=secret123"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in != nil {
			t.Fatal("expected SendEmail not to be called")
		}
	})

	t.Run("ses error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("ses down")
		fake := &fakeSES{err: boom}
		s := mustNewSES(t, fake, "noreply@example.com")

		err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/work/1", "https://example.com/manage/job/1?token=secret123")
		if !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func TestSESSendContact(t *testing.T) {
	t.Parallel()
	t.Run("sends contact email", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s := mustNewSES(t, fake, "noreply@example.com")

		err := s.SendContact(t.Context(), "poster@example.com", "reply+tok123@reply.example.com", "IKEA Desk", "https://example.com/for-sale/1", "Still available?")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in == nil {
			t.Fatal("expected SendEmail to be called")
		}
		const wantSource = `"Pyeonhee" <noreply@example.com>`
		if got := aws.ToString(fake.in.FromEmailAddress); got != wantSource {
			t.Fatalf("FromEmailAddress = %q, want %q", got, wantSource)
		}
		if fake.in.ConfigurationSetName != nil {
			t.Fatalf("ConfigurationSetName = %q, want nil", aws.ToString(fake.in.ConfigurationSetName))
		}
		if len(fake.in.Destination.ToAddresses) != 1 || fake.in.Destination.ToAddresses[0] != "poster@example.com" {
			t.Fatalf("ToAddresses = %+v", fake.in.Destination.ToAddresses)
		}
		if len(fake.in.ReplyToAddresses) != 1 || fake.in.ReplyToAddresses[0] != "reply+tok123@reply.example.com" {
			t.Fatalf("ReplyToAddresses = %+v", fake.in.ReplyToAddresses)
		}
		if got := aws.ToString(fake.in.Content.Simple.Subject.Data); got != "Message about: IKEA Desk" {
			t.Fatalf("Subject = %q", got)
		}
		body := aws.ToString(fake.in.Content.Simple.Body.Text.Data)
		if !strings.Contains(body, "https://example.com/for-sale/1") ||
			!strings.Contains(body, "Still available?") {
			t.Fatalf("Body = %q", body)
		}
		if strings.Contains(body, "From:") || strings.Contains(body, "reply+tok123@reply.example.com") {
			t.Fatalf("Body should not include From line or relay address = %q", body)
		}
	})

	missing := []struct {
		name    string
		to      string
		replyTo string
	}{
		{"missing to", "", "buyer@example.com"},
		{"missing replyTo", "poster@example.com", ""},
	}
	for _, tt := range missing {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeSES{}
			s := mustNewSES(t, fake, "noreply@example.com")

			if err := s.SendContact(t.Context(), tt.to, tt.replyTo, "IKEA Desk", "https://example.com/for-sale/1", "Still available?"); !errors.Is(err, ErrMissingAddress) {
				t.Fatalf("err = %v, want %v", err, ErrMissingAddress)
			}
			if fake.in != nil {
				t.Fatal("expected SendEmail not to be called")
			}
		})
	}

	t.Run("ses error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("ses down")
		fake := &fakeSES{err: boom}
		s := mustNewSES(t, fake, "noreply@example.com")

		err := s.SendContact(t.Context(), "poster@example.com", "buyer@example.com", "IKEA Desk", "https://example.com/for-sale/1", "Still available?")
		if !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func TestSESSendRelayReply(t *testing.T) {
	t.Parallel()
	t.Run("sends relay reply exposing poster email", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s := mustNewSES(t, fake, "noreply@example.com")

		err := s.SendRelayReply(t.Context(), "buyer@example.com", "poster@example.com", "IKEA Desk", "https://example.com/for-sale/1", "Yes, still available!")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in == nil {
			t.Fatal("expected SendEmail to be called")
		}
		const wantSource = `"Pyeonhee" <noreply@example.com>`
		if got := aws.ToString(fake.in.FromEmailAddress); got != wantSource {
			t.Fatalf("FromEmailAddress = %q, want %q", got, wantSource)
		}
		if fake.in.ConfigurationSetName != nil {
			t.Fatalf("ConfigurationSetName = %q, want nil", aws.ToString(fake.in.ConfigurationSetName))
		}
		if len(fake.in.Destination.ToAddresses) != 1 || fake.in.Destination.ToAddresses[0] != "buyer@example.com" {
			t.Fatalf("ToAddresses = %+v", fake.in.Destination.ToAddresses)
		}
		if len(fake.in.ReplyToAddresses) != 1 || fake.in.ReplyToAddresses[0] != "poster@example.com" {
			t.Fatalf("ReplyToAddresses = %+v", fake.in.ReplyToAddresses)
		}
		if got := aws.ToString(fake.in.Content.Simple.Subject.Data); got != "Reply about: IKEA Desk" {
			t.Fatalf("Subject = %q", got)
		}
		body := aws.ToString(fake.in.Content.Simple.Body.Text.Data)
		if !strings.Contains(body, "https://example.com/for-sale/1") ||
			!strings.Contains(body, "From: poster@example.com") ||
			!strings.Contains(body, "Yes, still available!") {
			t.Fatalf("Body = %q", body)
		}
	})

	missing := []struct {
		name    string
		to      string
		replyTo string
	}{
		{"missing to", "", "poster@example.com"},
		{"missing replyTo", "buyer@example.com", ""},
	}
	for _, tt := range missing {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeSES{}
			s := mustNewSES(t, fake, "noreply@example.com")
			if err := s.SendRelayReply(t.Context(), tt.to, tt.replyTo, "IKEA Desk", "https://example.com/for-sale/1", "Yes!"); !errors.Is(err, ErrMissingAddress) {
				t.Fatalf("err = %v, want %v", err, ErrMissingAddress)
			}
			if fake.in != nil {
				t.Fatal("expected SendEmail not to be called")
			}
		})
	}

	t.Run("ses error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("ses down")
		fake := &fakeSES{err: boom}
		s := mustNewSES(t, fake, "noreply@example.com")
		err := s.SendRelayReply(t.Context(), "buyer@example.com", "poster@example.com", "IKEA Desk", "https://example.com/for-sale/1", "Yes!")
		if !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func TestSESSourceFormatting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		from string
		want string
	}{
		{
			name: "bare email with whitespace",
			from: " noreply@example.com ",
			want: `"Pyeonhee" <noreply@example.com>`,
		},
		{
			name: "already formatted with display name",
			from: "Custom <noreply@example.com>",
			want: `"Custom" <noreply@example.com>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeSES{}
			s := mustNewSES(t, fake, tt.from)

			if err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/work/1", ""); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := aws.ToString(fake.in.FromEmailAddress); got != tt.want {
				t.Fatalf("FromEmailAddress = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSESOverrideTo(t *testing.T) {
	t.Parallel()

	t.Run("SendPublished redirects recipient and prefixes subject", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s, err := NewSES(Config{
			Client:     fake,
			From:       "noreply@example.com",
			OverrideTo: " dev@example.com ",
		})
		if err != nil {
			t.Fatalf("NewSES() unexpected error: %v", err)
		}

		err = s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/work/1", "https://example.com/manage/job/1?token=abc")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(fake.in.Destination.ToAddresses) != 1 || fake.in.Destination.ToAddresses[0] != "dev@example.com" {
			t.Fatalf("ToAddresses = %+v, want [dev@example.com]", fake.in.Destination.ToAddresses)
		}
		const wantSubject = "[DEV -> poster@example.com] Your post is published"
		if got := aws.ToString(fake.in.Content.Simple.Subject.Data); got != wantSubject {
			t.Fatalf("Subject = %q, want %q", got, wantSubject)
		}
		if body := aws.ToString(fake.in.Content.Simple.Body.Text.Data); !strings.Contains(body, "Go Engineer") {
			t.Fatalf("Body = %q, expected title", body)
		}
	})

	t.Run("SendPublished skips empty recipient even with OverrideTo", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s, err := NewSES(Config{Client: fake, From: "noreply@example.com", OverrideTo: "dev@example.com"})
		if err != nil {
			t.Fatalf("NewSES() unexpected error: %v", err)
		}

		if err := s.SendPublished(t.Context(), "", "Go Engineer", "https://example.com/work/1", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in != nil {
			t.Fatal("expected SendEmail not to be called")
		}
	})

	t.Run("SendContact redirects recipient and prefixes subject", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s, err := NewSES(Config{Client: fake, From: "noreply@example.com", OverrideTo: "dev@example.com"})
		if err != nil {
			t.Fatalf("NewSES() unexpected error: %v", err)
		}

		err = s.SendContact(t.Context(), "poster@example.com", "buyer@example.com", "IKEA Desk", "https://example.com/for-sale/1", "Still available?")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(fake.in.Destination.ToAddresses) != 1 || fake.in.Destination.ToAddresses[0] != "dev@example.com" {
			t.Fatalf("ToAddresses = %+v, want [dev@example.com]", fake.in.Destination.ToAddresses)
		}
		if len(fake.in.ReplyToAddresses) != 1 || fake.in.ReplyToAddresses[0] != "buyer@example.com" {
			t.Fatalf("ReplyToAddresses = %+v, want [buyer@example.com]", fake.in.ReplyToAddresses)
		}
		const wantSubject = "[DEV -> poster@example.com] Message about: IKEA Desk"
		if got := aws.ToString(fake.in.Content.Simple.Subject.Data); got != wantSubject {
			t.Fatalf("Subject = %q, want %q", got, wantSubject)
		}
		if body := aws.ToString(fake.in.Content.Simple.Body.Text.Data); !strings.Contains(body, "Still available?") {
			t.Fatalf("Body = %q, expected message", body)
		}
	})

	t.Run("SendRelayReply redirects recipient and prefixes subject", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s, err := NewSES(Config{Client: fake, From: "noreply@example.com", OverrideTo: "dev@example.com"})
		if err != nil {
			t.Fatalf("NewSES() unexpected error: %v", err)
		}

		err = s.SendRelayReply(t.Context(), "buyer@example.com", "poster@example.com", "IKEA Desk", "https://example.com/for-sale/1", "Yes!")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(fake.in.Destination.ToAddresses) != 1 || fake.in.Destination.ToAddresses[0] != "dev@example.com" {
			t.Fatalf("ToAddresses = %+v, want [dev@example.com]", fake.in.Destination.ToAddresses)
		}
		if len(fake.in.ReplyToAddresses) != 1 || fake.in.ReplyToAddresses[0] != "poster@example.com" {
			t.Fatalf("ReplyToAddresses = %+v, want [poster@example.com]", fake.in.ReplyToAddresses)
		}
		const wantSubject = "[DEV -> buyer@example.com] Reply about: IKEA Desk"
		if got := aws.ToString(fake.in.Content.Simple.Subject.Data); got != wantSubject {
			t.Fatalf("Subject = %q, want %q", got, wantSubject)
		}
	})
}

func TestSESConfigurationSet(t *testing.T) {
	t.Parallel()

	t.Run("SendPublished sets trimmed ConfigurationSetName", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s, err := NewSES(Config{Client: fake, From: "noreply@example.com", ConfigurationSet: " pyeonhee-mail "})
		if err != nil {
			t.Fatalf("NewSES() unexpected error: %v", err)
		}

		if err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/work/1", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := aws.ToString(fake.in.ConfigurationSetName); got != "pyeonhee-mail" {
			t.Fatalf("ConfigurationSetName = %q, want %q", got, "pyeonhee-mail")
		}
	})

	t.Run("SendContact sets trimmed ConfigurationSetName", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s, err := NewSES(Config{Client: fake, From: "noreply@example.com", ConfigurationSet: " pyeonhee-mail "})
		if err != nil {
			t.Fatalf("NewSES() unexpected error: %v", err)
		}

		if err := s.SendContact(t.Context(), "poster@example.com", "reply+tok@reply.example.com", "IKEA Desk", "https://example.com/for-sale/1", "Still available?"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := aws.ToString(fake.in.ConfigurationSetName); got != "pyeonhee-mail" {
			t.Fatalf("ConfigurationSetName = %q, want %q", got, "pyeonhee-mail")
		}
	})

	t.Run("SendRelayReply sets trimmed ConfigurationSetName", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s, err := NewSES(Config{Client: fake, From: "noreply@example.com", ConfigurationSet: " pyeonhee-mail "})
		if err != nil {
			t.Fatalf("NewSES() unexpected error: %v", err)
		}

		if err := s.SendRelayReply(t.Context(), "buyer@example.com", "poster@example.com", "IKEA Desk", "https://example.com/for-sale/1", "Yes!"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := aws.ToString(fake.in.ConfigurationSetName); got != "pyeonhee-mail" {
			t.Fatalf("ConfigurationSetName = %q, want %q", got, "pyeonhee-mail")
		}
	})

	t.Run("whitespace-only ConfigurationSet omits ConfigurationSetName", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSES{}
		s, err := NewSES(Config{Client: fake, From: "noreply@example.com", ConfigurationSet: "   "})
		if err != nil {
			t.Fatalf("NewSES() unexpected error: %v", err)
		}

		if err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/work/1", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in.ConfigurationSetName != nil {
			t.Fatalf("ConfigurationSetName = %q, want nil", aws.ToString(fake.in.ConfigurationSetName))
		}
	})
}

func TestRelayAddressAndParse(t *testing.T) {
	t.Parallel()
	if got := RelayAddress(" TOK123 ", " Reply.Example.COM "); got != "reply+tok123@reply.example.com" {
		t.Fatalf("RelayAddress() = %q, want reply+tok123@reply.example.com", got)
	}

	tests := []struct {
		name      string
		addr      string
		domain    string
		wantToken string
		wantOK    bool
	}{
		{"bare address", "reply+abc123@reply.example.com", "reply.example.com", "abc123", true},
		{"display name and mixed case", "Pyeonhee <REPLY+AbC123@Reply.Example.COM>", "reply.example.com", "abc123", true},
		{"wrong domain", "reply+abc123@other.example.com", "reply.example.com", "", false},
		{"missing prefix", "abc123@reply.example.com", "reply.example.com", "", false},
		{"empty token", "reply+@reply.example.com", "reply.example.com", "", false},
		{"empty domain", "reply+abc123@reply.example.com", "", "", false},
		{"malformed address", "not-an-email", "reply.example.com", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := ParseRelayToken(tt.addr, tt.domain)
			if ok != tt.wantOK || got != tt.wantToken {
				t.Fatalf("ParseRelayToken(%q, %q) = (%q, %v), want (%q, %v)", tt.addr, tt.domain, got, ok, tt.wantToken, tt.wantOK)
			}
		})
	}
}
