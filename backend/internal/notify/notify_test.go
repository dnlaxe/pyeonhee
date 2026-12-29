package notify

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
)

type fakeSNS struct {
	in  *sns.PublishInput
	err error
}

func (f *fakeSNS) Publish(_ context.Context, params *sns.PublishInput, _ ...func(*sns.Options)) (*sns.PublishOutput, error) {
	f.in = params
	if f.err != nil {
		return nil, f.err
	}
	return &sns.PublishOutput{}, nil
}

func TestNewSNS(t *testing.T) {
	t.Parallel()
	fake := &fakeSNS{}
	tests := []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{"missing client", Config{TopicARN: "arn:aws:sns:ap-northeast-2:123:alerts"}, ErrInvalidConfig},
		{"empty topic ARN", Config{Client: fake}, ErrInvalidConfig},
		{"whitespace topic ARN", Config{Client: fake, TopicARN: "   "}, ErrInvalidConfig},
		{"valid", Config{Client: fake, TopicARN: " arn:aws:sns:ap-northeast-2:123:alerts "}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewSNS(tt.cfg)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewSNS() err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	for _, arn := range []string{"", "   "} {
		t.Run("empty returns Nop", func(t *testing.T) {
			t.Parallel()
			n, err := New(Config{TopicARN: arn})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if _, ok := n.(Nop); !ok {
				t.Fatalf("notifier = %T, want notify.Nop", n)
			}
		})
	}

	t.Run("non-empty ARN with client returns SNS", func(t *testing.T) {
		t.Parallel()
		n, err := New(Config{Client: &fakeSNS{}, TopicARN: "arn:aws:sns:ap-northeast-2:123:alerts"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, ok := n.(*SNS); !ok {
			t.Fatalf("notifier = %T, want *notify.SNS", n)
		}
	})

	t.Run("non-empty ARN without client returns ErrInvalidConfig", func(t *testing.T) {
		t.Parallel()
		if _, err := New(Config{TopicARN: "arn:aws:sns:ap-northeast-2:123:alerts"}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want %v", err, ErrInvalidConfig)
		}
	})
}

func TestSNSNotifyReport(t *testing.T) {
	t.Parallel()

	t.Run("publishes formatted report alert", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSNS{}
		s, err := NewSNS(Config{
			Client:   fake,
			TopicARN: " arn:aws:sns:ap-northeast-2:123:alerts ",
		})
		if err != nil {
			t.Fatalf("NewSNS() unexpected error: %v", err)
		}

		err = s.NotifyReport(t.Context(), ReportAlert{
			ReportID:      "R123",
			ListingKind:   "job",
			ListingID:     "J456",
			ListingTitle:  "English Teacher",
			ListingURL:    "https://pyeonhee.com/work/J456",
			ReporterEmail: "alice@example.com",
			Message:       "This listing looks like a scam.",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in == nil {
			t.Fatal("expected Publish to be called")
		}
		if got := aws.ToString(fake.in.TopicArn); got != "arn:aws:sns:ap-northeast-2:123:alerts" {
			t.Fatalf("TopicArn = %q", got)
		}
		if got := aws.ToString(fake.in.Subject); got != "Pyeonhee report: job J456" {
			t.Fatalf("Subject = %q", got)
		}
		msg := aws.ToString(fake.in.Message)
		for _, want := range []string{
			"R123",
			"job",
			"J456",
			"English Teacher",
			"https://pyeonhee.com/work/J456",
			"alice@example.com",
			"This listing looks like a scam.",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("Message missing %q:\n%s", want, msg)
			}
		}
	})

	t.Run("sanitizes and caps subject for SNS ASCII limit", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSNS{}
		s, err := NewSNS(Config{Client: fake, TopicARN: "arn:aws:sns:ap-northeast-2:123:alerts"})
		if err != nil {
			t.Fatalf("NewSNS() unexpected error: %v", err)
		}

		err = s.NotifyReport(t.Context(), ReportAlert{
			ListingKind: "job\n한글",
			ListingID:   strings.Repeat("x", 150),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		subj := aws.ToString(fake.in.Subject)
		if subj == "" || len(subj) >= 100 {
			t.Fatalf("Subject len = %d (%q), want 1..99", len(subj), subj)
		}
		for i := range len(subj) {
			if subj[i] < 0x20 || subj[i] > 0x7e {
				t.Fatalf("Subject contains non-printable-ASCII byte %#x in %q", subj[i], subj)
			}
		}
	})

	t.Run("sns error propagates wrapped", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("sns down")
		fake := &fakeSNS{err: boom}
		s, err := NewSNS(Config{Client: fake, TopicARN: "arn:aws:sns:ap-northeast-2:123:alerts"})
		if err != nil {
			t.Fatalf("NewSNS() unexpected error: %v", err)
		}

		err = s.NotifyReport(t.Context(), ReportAlert{ReportID: "R1", ListingKind: "job", ListingID: "J1"})
		if !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func TestNopNotifySpamFlag(t *testing.T) {
	t.Parallel()
	if err := (Nop{}).NotifySpamFlag(t.Context(), SpamAlert{ListingKind: "for_sale", ListingID: "F1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSNSNotifySpamFlag(t *testing.T) {
	t.Parallel()

	t.Run("publishes formatted review alert", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSNS{}
		s, err := NewSNS(Config{
			Client:   fake,
			TopicARN: " arn:aws:sns:ap-northeast-2:123:alerts ",
		})
		if err != nil {
			t.Fatalf("NewSNS() unexpected error: %v", err)
		}

		err = s.NotifySpamFlag(t.Context(), SpamAlert{
			ListingKind:  "for_sale",
			ListingID:    "F123",
			ListingTitle: "Cheap iPhone bulk deal",
			ListingURL:   "https://pyeonhee.com/for-sale/F123",
			Decision:     "review",
			Confidence:   0.62,
			Reason:       "Possible commercial reseller spam.",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.in == nil {
			t.Fatal("expected Publish to be called")
		}
		if got := aws.ToString(fake.in.TopicArn); got != "arn:aws:sns:ap-northeast-2:123:alerts" {
			t.Fatalf("TopicArn = %q", got)
		}
		if got := aws.ToString(fake.in.Subject); got != "Pyeonhee spam review: for_sale F123" {
			t.Fatalf("Subject = %q", got)
		}
		msg := aws.ToString(fake.in.Message)
		for _, want := range []string{
			"for_sale",
			"F123",
			"Cheap iPhone bulk deal",
			"https://pyeonhee.com/for-sale/F123",
			"review",
			"0.62",
			"Possible commercial reseller spam.",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("Message missing %q:\n%s", want, msg)
			}
		}
		if strings.Contains(msg, "Error:") {
			t.Errorf("Message should omit Error line when Err is empty:\n%s", msg)
		}
	})

	t.Run("includes error details on fail-open alert", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSNS{}
		s, err := NewSNS(Config{Client: fake, TopicARN: "arn:aws:sns:ap-northeast-2:123:alerts"})
		if err != nil {
			t.Fatalf("NewSNS() unexpected error: %v", err)
		}

		err = s.NotifySpamFlag(t.Context(), SpamAlert{
			ListingKind:  "work",
			ListingID:    "W9",
			ListingTitle: "Barista",
			ListingURL:   "https://pyeonhee.com/work/W9",
			Decision:     "error",
			Err:          "bedrock converse: context deadline exceeded",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := aws.ToString(fake.in.Subject); got != "Pyeonhee spam error: work W9" {
			t.Fatalf("Subject = %q", got)
		}
		msg := aws.ToString(fake.in.Message)
		if !strings.Contains(msg, "Error: bedrock converse: context deadline exceeded") {
			t.Errorf("Message missing error detail:\n%s", msg)
		}
	})

	t.Run("sanitizes and caps subject for SNS ASCII limit", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSNS{}
		s, err := NewSNS(Config{Client: fake, TopicARN: "arn:aws:sns:ap-northeast-2:123:alerts"})
		if err != nil {
			t.Fatalf("NewSNS() unexpected error: %v", err)
		}

		err = s.NotifySpamFlag(t.Context(), SpamAlert{
			Decision:    "review\n한글",
			ListingKind: "for_sale",
			ListingID:   strings.Repeat("x", 150),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		subj := aws.ToString(fake.in.Subject)
		if subj == "" || len(subj) >= 100 {
			t.Fatalf("Subject len = %d (%q), want 1..99", len(subj), subj)
		}
		for i := range len(subj) {
			if subj[i] < 0x20 || subj[i] > 0x7e {
				t.Fatalf("Subject contains non-printable-ASCII byte %#x in %q", subj[i], subj)
			}
		}
	})

	t.Run("sns error propagates wrapped", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("sns down")
		fake := &fakeSNS{err: boom}
		s, err := NewSNS(Config{Client: fake, TopicARN: "arn:aws:sns:ap-northeast-2:123:alerts"})
		if err != nil {
			t.Fatalf("NewSNS() unexpected error: %v", err)
		}

		err = s.NotifySpamFlag(t.Context(), SpamAlert{ListingKind: "work", ListingID: "W1", Decision: "review"})
		if !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}
