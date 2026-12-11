package relay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type fakeStore struct {
	item       store.RelayItem
	err        error
	gotToken   string
	gotPoster  string
	gotReplied string
	gotNow     int64
	calls      int
}

func (f *fakeStore) ClaimRelay(_ context.Context, token, posterEmail, repliedAt string, now int64) (store.RelayItem, error) {
	f.calls++
	f.gotToken = token
	f.gotPoster = posterEmail
	f.gotReplied = repliedAt
	f.gotNow = now
	if f.err != nil {
		return store.RelayItem{}, f.err
	}
	return f.item, nil
}

type fakeMailer struct {
	to      string
	replyTo string
	title   string
	link    string
	message string
	calls   int
	err     error
}

func (f *fakeMailer) SendRelayReply(_ context.Context, to, replyTo, title, link, message string) error {
	f.calls++
	f.to = to
	f.replyTo = replyTo
	f.title = title
	f.link = link
	f.message = message
	return f.err
}

type fakeS3 struct {
	body      string
	getErr    error
	deleteErr error
	gotBucket string
	gotKey    string
	deleted   []string
}

func (f *fakeS3) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.gotBucket = aws.ToString(in.Bucket)
	f.gotKey = aws.ToString(in.Key)
	if f.getErr != nil {
		return nil, f.getErr
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

func (f *fakeS3) DeleteObject(_ context.Context, in *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	f.deleted = append(f.deleted, aws.ToString(in.Key))
	return &s3.DeleteObjectOutput{}, f.deleteErr
}

func sampleEvent() events.SimpleEmailEvent {
	return events.SimpleEmailEvent{
		Records: []events.SimpleEmailRecord{{
			SES: events.SimpleEmailService{
				Mail: events.SimpleEmailMessage{
					MessageID: "msg-123",
					Source:    "poster@example.com",
					CommonHeaders: events.SimpleEmailCommonHeaders{
						From: []string{"Poster <Poster@Example.com>"},
					},
				},
				Receipt: events.SimpleEmailReceipt{
					Recipients:   []string{"reply+tok123@reply.pyeonhee.com"},
					SpamVerdict:  events.SimpleEmailVerdict{Status: "PASS"},
					VirusVerdict: events.SimpleEmailVerdict{Status: "PASS"},
				},
			},
		}},
	}
}

const sampleRawEmail = "From: poster@example.com\r\nTo: reply+tok123@reply.pyeonhee.com\r\nSubject: Re: Message about: Used Bike\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nYes, it is still available!"

func TestNew(t *testing.T) {
	t.Parallel()
	st, ml, s3c := &fakeStore{}, &fakeMailer{}, &fakeS3{}
	tests := []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{"missing store", Config{Mail: ml, S3: s3c, Bucket: "b", RelayDomain: "reply.pyeonhee.com"}, ErrInvalidConfig},
		{"missing mail", Config{Store: st, S3: s3c, Bucket: "b", RelayDomain: "reply.pyeonhee.com"}, ErrInvalidConfig},
		{"missing s3", Config{Store: st, Mail: ml, Bucket: "b", RelayDomain: "reply.pyeonhee.com"}, ErrInvalidConfig},
		{"empty bucket", Config{Store: st, Mail: ml, S3: s3c, RelayDomain: "reply.pyeonhee.com"}, ErrInvalidConfig},
		{"empty relay domain", Config{Store: st, Mail: ml, S3: s3c, Bucket: "b"}, ErrInvalidConfig},
		{"valid", Config{Store: st, Mail: ml, S3: s3c, Bucket: " b ", RelayDomain: " Reply.Pyeonhee.COM ", DevOverride: " Dev@Example.COM "}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := New(tt.cfg)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("New() err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestHandleEventForwardsReply(t *testing.T) {
	t.Parallel()
	fixedNow := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	st := &fakeStore{item: store.RelayItem{
		Token:        "tok123",
		ListingTitle: "Used Bike",
		ListingURL:   "https://pyeonhee.com/for-sale/M1",
		SenderEmail:  "buyer@example.com",
		PosterEmail:  "poster@example.com",
	}}
	ml := &fakeMailer{}
	s3c := &fakeS3{body: sampleRawEmail}

	p, err := New(Config{
		Store:       st,
		Mail:        ml,
		S3:          s3c,
		Bucket:      "inbound-bucket",
		KeyPrefix:   "inbound/",
		RelayDomain: "reply.pyeonhee.com",
		Now:         func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := p.HandleEvent(t.Context(), sampleEvent()); err != nil {
		t.Fatalf("HandleEvent() unexpected error: %v", err)
	}
	if s3c.gotBucket != "inbound-bucket" || s3c.gotKey != "inbound/msg-123" {
		t.Fatalf("S3 GetObject = (%q, %q)", s3c.gotBucket, s3c.gotKey)
	}
	if st.calls != 1 || st.gotToken != "tok123" || st.gotPoster != "poster@example.com" || st.gotReplied != fixedNow.Format(time.RFC3339) || st.gotNow != fixedNow.Unix() {
		t.Fatalf("ClaimRelay = calls=%d token=%q poster=%q replied=%q now=%d", st.calls, st.gotToken, st.gotPoster, st.gotReplied, st.gotNow)
	}
	if ml.calls != 1 || ml.to != "buyer@example.com" || ml.replyTo != "poster@example.com" ||
		ml.title != "Used Bike" || ml.link != "https://pyeonhee.com/for-sale/M1" || ml.message != "Yes, it is still available!" {
		t.Fatalf("SendRelayReply = %+v", ml)
	}
	if len(s3c.deleted) != 1 || s3c.deleted[0] != "inbound/msg-123" {
		t.Fatalf("deleted = %v, want [inbound/msg-123]", s3c.deleted)
	}
}

func TestHandleEventDevOverride(t *testing.T) {
	t.Parallel()
	t.Run("reply from DevOverride relaxes posterEmail match", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{item: store.RelayItem{SenderEmail: "buyer@example.com", PosterEmail: "fake-poster@example.com", ListingTitle: "Bike", ListingURL: "https://pyeonhee.com/for-sale/1"}}
		ml := &fakeMailer{}
		s3c := &fakeS3{body: sampleRawEmail}
		p, err := New(Config{Store: st, Mail: ml, S3: s3c, Bucket: "b", RelayDomain: "reply.pyeonhee.com", DevOverride: "dev@example.com"})
		if err != nil {
			t.Fatal(err)
		}

		ev := sampleEvent()
		ev.Records[0].SES.Mail.Source = "dev@example.com"
		ev.Records[0].SES.Mail.CommonHeaders.From = []string{"Dev <DEV@Example.com>"}
		if err := p.HandleEvent(t.Context(), ev); err != nil {
			t.Fatal(err)
		}
		if st.gotPoster != "" {
			t.Fatalf("gotPoster = %q, want empty when replier matches DevOverride", st.gotPoster)
		}
	})

	t.Run("reply from other sender still checks posterEmail", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{item: store.RelayItem{SenderEmail: "buyer@example.com", PosterEmail: "poster@example.com", ListingTitle: "Bike", ListingURL: "https://pyeonhee.com/for-sale/1"}}
		ml := &fakeMailer{}
		s3c := &fakeS3{body: sampleRawEmail}
		p, err := New(Config{Store: st, Mail: ml, S3: s3c, Bucket: "b", RelayDomain: "reply.pyeonhee.com", DevOverride: "dev@example.com"})
		if err != nil {
			t.Fatal(err)
		}

		if err := p.HandleEvent(t.Context(), sampleEvent()); err != nil {
			t.Fatal(err)
		}
		if st.gotPoster != "poster@example.com" {
			t.Fatalf("gotPoster = %q, want poster@example.com", st.gotPoster)
		}
	})
}

func TestHandleEventIgnoresInvalidMail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*events.SimpleEmailEvent)
		raw    string
	}{
		{"spam FAIL", func(e *events.SimpleEmailEvent) { e.Records[0].SES.Receipt.SpamVerdict.Status = "FAIL" }, sampleRawEmail},
		{"virus FAIL", func(e *events.SimpleEmailEvent) { e.Records[0].SES.Receipt.VirusVerdict.Status = "FAIL" }, sampleRawEmail},
		{"empty envelope sender", func(e *events.SimpleEmailEvent) { e.Records[0].SES.Mail.Source = "" }, sampleRawEmail},
		{"angle bounce sender", func(e *events.SimpleEmailEvent) { e.Records[0].SES.Mail.Source = "<>" }, sampleRawEmail},
		{"auto-submitted header", func(e *events.SimpleEmailEvent) {
			e.Records[0].SES.Mail.Headers = []events.SimpleEmailHeader{{Name: "Auto-Submitted", Value: "auto-replied"}}
		}, sampleRawEmail},
		{"precedence bulk", func(e *events.SimpleEmailEvent) {
			e.Records[0].SES.Mail.Headers = []events.SimpleEmailHeader{{Name: "Precedence", Value: "bulk"}}
		}, sampleRawEmail},
		{"non-matching recipient", func(e *events.SimpleEmailEvent) {
			e.Records[0].SES.Receipt.Recipients = []string{"other@reply.pyeonhee.com"}
		}, sampleRawEmail},
		{"empty reply body", func(*events.SimpleEmailEvent) {}, "From: poster@example.com\r\nContent-Type: text/plain\r\n\r\n   \r\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st, ml, s3c := &fakeStore{}, &fakeMailer{}, &fakeS3{body: tt.raw}
			p, err := New(Config{Store: st, Mail: ml, S3: s3c, Bucket: "b", KeyPrefix: "inbound/", RelayDomain: "reply.pyeonhee.com"})
			if err != nil {
				t.Fatal(err)
			}
			ev := sampleEvent()
			tt.mutate(&ev)
			if err := p.HandleEvent(t.Context(), ev); err != nil {
				t.Fatalf("HandleEvent() err = %v, want nil", err)
			}
			if st.calls != 0 || ml.calls != 0 {
				t.Fatalf("expected no claim/send, got store=%d mail=%d", st.calls, ml.calls)
			}
			if len(s3c.deleted) != 1 || s3c.deleted[0] != "inbound/msg-123" {
				t.Fatalf("expected S3 cleanup, deleted = %v", s3c.deleted)
			}
		})
	}
}

func TestHandleEventRelayUnavailableDropsSilently(t *testing.T) {
	t.Parallel()
	st := &fakeStore{err: store.ErrRelayUnavailable}
	ml := &fakeMailer{}
	s3c := &fakeS3{body: sampleRawEmail}
	p, err := New(Config{Store: st, Mail: ml, S3: s3c, Bucket: "b", RelayDomain: "reply.pyeonhee.com"})
	if err != nil {
		t.Fatal(err)
	}

	if err := p.HandleEvent(t.Context(), sampleEvent()); err != nil {
		t.Fatalf("HandleEvent() err = %v, want nil", err)
	}
	if ml.calls != 0 {
		t.Fatalf("SendRelayReply calls = %d, want 0", ml.calls)
	}
	if len(s3c.deleted) != 1 {
		t.Fatalf("expected S3 object deleted, got %v", s3c.deleted)
	}
}

func TestHandleEventTransientErrorsPropagate(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")

	t.Run("S3 GetObject error returns without claiming or deleting", func(t *testing.T) {
		t.Parallel()
		st, ml, s3c := &fakeStore{}, &fakeMailer{}, &fakeS3{getErr: boom}
		p, _ := New(Config{Store: st, Mail: ml, S3: s3c, Bucket: "b", RelayDomain: "reply.pyeonhee.com"})
		if err := p.HandleEvent(t.Context(), sampleEvent()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if st.calls != 0 || ml.calls != 0 || len(s3c.deleted) != 0 {
			t.Fatalf("unexpected side effects: store=%d mail=%d deleted=%v", st.calls, ml.calls, s3c.deleted)
		}
	})

	t.Run("DynamoDB error returns without sending", func(t *testing.T) {
		t.Parallel()
		st, ml, s3c := &fakeStore{err: boom}, &fakeMailer{}, &fakeS3{body: sampleRawEmail}
		p, _ := New(Config{Store: st, Mail: ml, S3: s3c, Bucket: "b", RelayDomain: "reply.pyeonhee.com"})
		if err := p.HandleEvent(t.Context(), sampleEvent()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if ml.calls != 0 {
			t.Fatalf("SendRelayReply calls = %d, want 0", ml.calls)
		}
	})

	t.Run("SendRelayReply error propagates", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{item: store.RelayItem{SenderEmail: "buyer@example.com", PosterEmail: "poster@example.com", ListingTitle: "Bike", ListingURL: "https://pyeonhee.com/for-sale/1"}}
		ml, s3c := &fakeMailer{err: boom}, &fakeS3{body: sampleRawEmail}
		p, _ := New(Config{Store: st, Mail: ml, S3: s3c, Bucket: "b", RelayDomain: "reply.pyeonhee.com"})
		if err := p.HandleEvent(t.Context(), sampleEvent()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})

	t.Run("S3 DeleteObject error logs warning and returns nil", func(t *testing.T) {
		t.Parallel()
		var logs bytes.Buffer
		st := &fakeStore{item: store.RelayItem{SenderEmail: "buyer@example.com", PosterEmail: "poster@example.com", ListingTitle: "Bike", ListingURL: "https://pyeonhee.com/for-sale/1"}}
		ml, s3c := &fakeMailer{}, &fakeS3{body: sampleRawEmail, deleteErr: boom}
		p, _ := New(Config{
			Store:       st,
			Mail:        ml,
			S3:          s3c,
			Bucket:      "b",
			RelayDomain: "reply.pyeonhee.com",
			Logger:      slog.New(slog.NewTextHandler(&logs, nil)),
		})
		if err := p.HandleEvent(t.Context(), sampleEvent()); err != nil {
			t.Fatalf("HandleEvent() err = %v, want nil", err)
		}
		if ml.calls != 1 || !strings.Contains(logs.String(), "delete inbound mail failed") {
			t.Fatalf("ml.calls=%d logs=%q", ml.calls, logs.String())
		}
	})
}
