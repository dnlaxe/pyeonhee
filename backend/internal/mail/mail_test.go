package mail

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ses"
)

type fakeSES struct {
	in  *ses.SendEmailInput
	err error
}

func (f *fakeSES) SendEmail(_ context.Context, params *ses.SendEmailInput, _ ...func(*ses.Options)) (*ses.SendEmailOutput, error) {
	f.in = params
	if f.err != nil {
		return nil, f.err
	}
	return &ses.SendEmailOutput{}, nil
}

func TestNewEmptyFromReturnsNop(t *testing.T) {
	for _, from := range []string{"", "   "} {
		t.Run(from, func(t *testing.T) {
			sender, err := New(t.Context(), from)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if _, ok := sender.(Nop); !ok {
				t.Fatalf("sender = %T, want mail.Nop", sender)
			}
		})
	}
}

func TestNop(t *testing.T) {
	var n Nop
	if err := n.SendPublished(t.Context(), "a@example.com", "Title", "https://example.com", "https://example.com/manage/job/1?token=secret"); err != nil {
		t.Fatalf("SendPublished err = %v, want nil", err)
	}
	if err := n.SendContact(t.Context(), "a@example.com", "b@example.com", "Title", "https://example.com", "hi"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("SendContact err = %v, want %v", err, ErrNotConfigured)
	}
}

func TestSESSendPublished(t *testing.T) {
	t.Run("sends published email", func(t *testing.T) {
		fake := &fakeSES{}
		s := NewSES(fake, "noreply@example.com")

		manageURL := "https://example.com/manage/job/1?token=secret123"
		err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/jobs/1", manageURL)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in == nil {
			t.Fatal("expected SendEmail to be called")
		}
		const wantSource = `"Pyeonhee" <noreply@example.com>`
		if got := aws.ToString(fake.in.Source); got != wantSource {
			t.Fatalf("Source = %q, want %q", got, wantSource)
		}
		if len(fake.in.Destination.ToAddresses) != 1 || fake.in.Destination.ToAddresses[0] != "poster@example.com" {
			t.Fatalf("ToAddresses = %+v", fake.in.Destination.ToAddresses)
		}
		if len(fake.in.ReplyToAddresses) != 0 {
			t.Fatalf("ReplyToAddresses = %+v, want empty", fake.in.ReplyToAddresses)
		}
		if got := aws.ToString(fake.in.Message.Subject.Data); got != "Your post is published" {
			t.Fatalf("Subject = %q", got)
		}
		body := aws.ToString(fake.in.Message.Body.Text.Data)
		if !strings.Contains(body, "Go Engineer") ||
			!strings.Contains(body, "https://example.com/jobs/1") ||
			!strings.Contains(body, manageURL) {
			t.Fatalf("Body = %q", body)
		}
	})

	t.Run("empty manageLink omits takedown section", func(t *testing.T) {
		fake := &fakeSES{}
		s := NewSES(fake, "noreply@example.com")

		if err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/jobs/1", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		body := aws.ToString(fake.in.Message.Body.Text.Data)
		if strings.Contains(body, "take") || strings.Contains(body, "manage") {
			t.Fatalf("unexpected takedown section in body = %q", body)
		}
	})

	t.Run("empty recipient skips send", func(t *testing.T) {
		fake := &fakeSES{}
		s := NewSES(fake, "noreply@example.com")

		if err := s.SendPublished(t.Context(), "", "Go Engineer", "https://example.com/jobs/1", "https://example.com/manage/job/1?token=secret123"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in != nil {
			t.Fatal("expected SendEmail not to be called")
		}
	})

	t.Run("ses error propagates", func(t *testing.T) {
		boom := errors.New("ses down")
		fake := &fakeSES{err: boom}
		s := NewSES(fake, "noreply@example.com")

		err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/jobs/1", "https://example.com/manage/job/1?token=secret123")
		if !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func TestSESSendContact(t *testing.T) {
	t.Run("sends contact email", func(t *testing.T) {
		fake := &fakeSES{}
		s := NewSES(fake, "noreply@example.com")

		err := s.SendContact(t.Context(), "poster@example.com", "buyer@example.com", "IKEA Desk", "https://example.com/market/1", "Still available?")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in == nil {
			t.Fatal("expected SendEmail to be called")
		}
		const wantSource = `"Pyeonhee" <noreply@example.com>`
		if got := aws.ToString(fake.in.Source); got != wantSource {
			t.Fatalf("Source = %q, want %q", got, wantSource)
		}
		if len(fake.in.Destination.ToAddresses) != 1 || fake.in.Destination.ToAddresses[0] != "poster@example.com" {
			t.Fatalf("ToAddresses = %+v", fake.in.Destination.ToAddresses)
		}
		if len(fake.in.ReplyToAddresses) != 1 || fake.in.ReplyToAddresses[0] != "buyer@example.com" {
			t.Fatalf("ReplyToAddresses = %+v", fake.in.ReplyToAddresses)
		}
		if got := aws.ToString(fake.in.Message.Subject.Data); got != "Message about: IKEA Desk" {
			t.Fatalf("Subject = %q", got)
		}
		body := aws.ToString(fake.in.Message.Body.Text.Data)
		if !strings.Contains(body, "https://example.com/market/1") ||
			!strings.Contains(body, "buyer@example.com") ||
			!strings.Contains(body, "Still available?") {
			t.Fatalf("Body = %q", body)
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
			fake := &fakeSES{}
			s := NewSES(fake, "noreply@example.com")

			if err := s.SendContact(t.Context(), tt.to, tt.replyTo, "IKEA Desk", "https://example.com/market/1", "Still available?"); !errors.Is(err, ErrMissingAddress) {
				t.Fatalf("err = %v, want %v", err, ErrMissingAddress)
			}
			if fake.in != nil {
				t.Fatal("expected SendEmail not to be called")
			}
		})
	}

	t.Run("ses error propagates", func(t *testing.T) {
		boom := errors.New("ses down")
		fake := &fakeSES{err: boom}
		s := NewSES(fake, "noreply@example.com")

		err := s.SendContact(t.Context(), "poster@example.com", "buyer@example.com", "IKEA Desk", "https://example.com/market/1", "Still available?")
		if !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func TestSESSourceFormatting(t *testing.T) {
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
			fake := &fakeSES{}
			s := NewSES(fake, tt.from)

			if err := s.SendPublished(t.Context(), "poster@example.com", "Go Engineer", "https://example.com/jobs/1", ""); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := aws.ToString(fake.in.Source); got != tt.want {
				t.Fatalf("Source = %q, want %q", got, tt.want)
			}
		})
	}
}
