package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func postContact(t *testing.T, st *fakeStore, body string) *httptest.ResponseRecorder {
	t.Helper()
	a := mustNewApp(t, Config{
		Store:    st,
		BotCheck: botcheck.Mock{Password: "secret"},
		Mail:     mail.Nop{},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.contact(rec, req)
	return rec
}

func TestContactValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		body     string
		wantKeys []string
	}{
		{
			name:     "missing email with valid message",
			body:     `{"kind":"work","id":"JOB1","email":"","message":"Hello there","botCheckToken":"secret"}`,
			wantKeys: []string{"email"},
		},
		{
			name:     "invalid email format",
			body:     `{"kind":"work","id":"JOB1","email":"not-an-email","message":"Hello there","botCheckToken":"secret"}`,
			wantKeys: []string{"email"},
		},
		{
			name:     "missing message with valid email",
			body:     `{"kind":"work","id":"JOB1","email":"alice@example.com","message":"","botCheckToken":"secret"}`,
			wantKeys: []string{"message"},
		},
		{
			name:     "missing both email and message",
			body:     `{"kind":"work","id":"JOB1","email":"","message":"","botCheckToken":"secret"}`,
			wantKeys: []string{"email", "message"},
		},
		{
			name:     "email too long",
			body:     `{"kind":"work","id":"JOB1","email":"` + strings.Repeat("a", maxEmailLength) + `@b.co","message":"Hello there","botCheckToken":"secret"}`,
			wantKeys: []string{"email"},
		},
		{
			name:     "message too short",
			body:     `{"kind":"work","id":"JOB1","email":"alice@example.com","message":"hi","botCheckToken":"secret"}`,
			wantKeys: []string{"message"},
		},
		{
			name:     "message too long",
			body:     `{"kind":"work","id":"JOB1","email":"alice@example.com","message":"` + strings.Repeat("a", maxShortMessageLength+1) + `","botCheckToken":"secret"}`,
			wantKeys: []string{"message"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postContact(t, &fakeStore{}, tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d, body = %q", rec.Code, http.StatusBadRequest, rec.Body.String())
			}

			var resp struct {
				Errors map[string]string `json:"errors"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if len(resp.Errors) != len(tt.wantKeys) {
				t.Fatalf("errors = %v, want keys %v", resp.Errors, tt.wantKeys)
			}
			for _, key := range tt.wantKeys {
				if resp.Errors[key] == "" {
					t.Errorf("missing expected validation error for %q in %v", key, resp.Errors)
				}
			}
		})
	}
}

func TestContactRejectsExpiredListings(t *testing.T) {
	t.Parallel()
	past := time.Now().Add(-time.Minute).Unix()
	tests := []struct {
		name string
		st   *fakeStore
		body string
	}{
		{
			name: "expired job",
			st: &fakeStore{job: &store.WorkItem{
				ID:          "JOB1",
				PosterEmail: "poster@example.com",
				EmailOption: "hide",
				Status:      store.StatusPublished,
				ExpiresAt:   past,
			}},
			body: `{"kind":"work","id":"JOB1","email":"alice@example.com","message":"Hello, is this still open?","botCheckToken":"secret"}`,
		},
		{
			name: "expired market",
			st: &fakeStore{market: &store.ForSaleItem{
				ID:          "M1",
				PosterEmail: "poster@example.com",
				EmailOption: "hide",
				Status:      store.StatusPublished,
				ExpiresAt:   past,
			}},
			body: `{"kind":"for-sale","id":"M1","email":"alice@example.com","message":"Hello, is this still available?","botCheckToken":"secret"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postContact(t, tt.st, tt.body)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404, body = %q", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestContactCreatesRelayAndSendsAnonymousEmail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		kind      store.EntityType
		id        string
		st        *fakeStore
		wantTitle string
		wantURL   string
	}{
		{
			name: "job",
			kind: store.EntityWork,
			id:   "JOB1",
			st: &fakeStore{job: &store.WorkItem{
				ID:          "JOB1",
				Title:       "Go Developer",
				PosterEmail: "poster@example.com",
				EmailOption: store.EmailOptionHide,
				Status:      store.StatusPublished,
			}},
			wantTitle: "Go Developer",
			wantURL:   "https://pyeonhee.com/work/JOB1",
		},
		{
			name: "market",
			kind: store.EntityForSale,
			id:   "M1",
			st: &fakeStore{market: &store.ForSaleItem{
				ID:          "M1",
				Title:       "Used Bike",
				PosterEmail: "poster@example.com",
				EmailOption: store.EmailOptionHide,
				Status:      store.StatusPublished,
			}},
			wantTitle: "Used Bike",
			wantURL:   "https://pyeonhee.com/for-sale/M1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mailer := &fakeMail{}
			a := mustNewApp(t, Config{
				Store:           tt.st,
				BotCheck:        botcheck.Mock{Password: "secret"},
				Mail:            mailer,
				SiteURL:         "https://pyeonhee.com/",
				MailRelayDomain: "Reply.Pyeonhee.com",
			})
			body := `{"kind":"` + string(tt.kind) + `","id":"` + tt.id + `","email":"alice@example.com","message":"Hello, is this still open?","botCheckToken":"secret"}`
			req := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(body))
			rec := httptest.NewRecorder()
			a.contact(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200, body = %q", rec.Code, rec.Body.String())
			}
			if tt.st.relay == nil {
				t.Fatal("expected relay item to be saved")
			}
			r := tt.st.relay
			if r.Token == "" || r.Token != strings.ToLower(r.Token) {
				t.Fatalf("Token = %q, want non-empty lowercase token", r.Token)
			}
			if r.PK != store.RelayPK(r.Token) || r.SK != store.SortKeyMeta || r.EntityType != store.EntityRelay {
				t.Fatalf("relay keys = %+v", r)
			}
			if r.SenderEmail != "alice@example.com" || r.PosterEmail != "poster@example.com" ||
				r.ListingKind != tt.kind || r.ListingID != tt.id || r.ListingTitle != tt.wantTitle || r.ListingURL != tt.wantURL {
				t.Fatalf("relay item = %+v", r)
			}
			minTTL := time.Now().Add(store.RelayTTL - time.Minute).Unix()
			if r.TTL < minTTL {
				t.Fatalf("TTL = %d, want >= %d", r.TTL, minTTL)
			}
			if mailer.contactCalls != 1 {
				t.Fatalf("SendContact calls = %d, want 1", mailer.contactCalls)
			}
			wantReplyTo := "reply+" + r.Token + "@reply.pyeonhee.com"
			if mailer.contactTo != "poster@example.com" || mailer.contactReplyTo != wantReplyTo ||
				mailer.contactTitle != tt.wantTitle || mailer.contactLink != tt.wantURL ||
				mailer.contactMessage != "Hello, is this still open?" {
				t.Fatalf("SendContact got (%q, %q, %q, %q, %q)",
					mailer.contactTo, mailer.contactReplyTo, mailer.contactTitle, mailer.contactLink, mailer.contactMessage)
			}
		})
	}
}

func TestContactRelayErrors(t *testing.T) {
	t.Parallel()
	validBody := `{"kind":"work","id":"JOB1","email":"alice@example.com","message":"Hello, is this still open?","botCheckToken":"secret"}`
	liveJob := func() *store.WorkItem {
		return &store.WorkItem{ID: "JOB1", Title: "Go Dev", PosterEmail: "poster@example.com", EmailOption: store.EmailOptionHide, Status: store.StatusPublished}
	}

	t.Run("missing relay domain fails without saving or sending", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{job: liveJob()}
		mailer := &fakeMail{}
		a := mustNewApp(t, Config{Store: st, BotCheck: botcheck.Mock{Password: "secret"}, Mail: mailer})
		req := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(validBody))
		rec := httptest.NewRecorder()
		a.contact(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if st.relay != nil || mailer.contactCalls != 0 {
			t.Fatalf("expected no relay save or mail send, got relay=%v calls=%d", st.relay, mailer.contactCalls)
		}
	})

	t.Run("PutRelay error fails without sending", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{job: liveJob(), relayErr: errors.New("ddb down")}
		mailer := &fakeMail{}
		a := mustNewApp(t, Config{Store: st, BotCheck: botcheck.Mock{Password: "secret"}, Mail: mailer, MailRelayDomain: "reply.pyeonhee.com"})
		req := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(validBody))
		rec := httptest.NewRecorder()
		a.contact(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if mailer.contactCalls != 0 {
			t.Fatalf("SendContact calls = %d, want 0", mailer.contactCalls)
		}
	})

	t.Run("SendContact error returns 500", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{job: liveJob()}
		mailer := &fakeMail{contactErr: errors.New("ses down")}
		a := mustNewApp(t, Config{Store: st, BotCheck: botcheck.Mock{Password: "secret"}, Mail: mailer, MailRelayDomain: "reply.pyeonhee.com"})
		req := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(validBody))
		rec := httptest.NewRecorder()
		a.contact(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})
}
