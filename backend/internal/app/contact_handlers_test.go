package app

import (
	"encoding/json"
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
			body:     `{"kind":"job","id":"JOB1","email":"","message":"Hello there","password":"secret"}`,
			wantKeys: []string{"email"},
		},
		{
			name:     "invalid email format",
			body:     `{"kind":"job","id":"JOB1","email":"not-an-email","message":"Hello there","password":"secret"}`,
			wantKeys: []string{"email"},
		},
		{
			name:     "missing message with valid email",
			body:     `{"kind":"job","id":"JOB1","email":"alice@example.com","message":"","password":"secret"}`,
			wantKeys: []string{"message"},
		},
		{
			name:     "missing both email and message",
			body:     `{"kind":"job","id":"JOB1","email":"","message":"","password":"secret"}`,
			wantKeys: []string{"email", "message"},
		},
		{
			name:     "email too long",
			body:     `{"kind":"job","id":"JOB1","email":"` + strings.Repeat("a", maxEmailLength) + `@b.co","message":"Hello there","password":"secret"}`,
			wantKeys: []string{"email"},
		},
		{
			name:     "message too short",
			body:     `{"kind":"job","id":"JOB1","email":"alice@example.com","message":"hi","password":"secret"}`,
			wantKeys: []string{"message"},
		},
		{
			name:     "message too long",
			body:     `{"kind":"job","id":"JOB1","email":"alice@example.com","message":"` + strings.Repeat("a", maxShortMessageLength+1) + `","password":"secret"}`,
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
			st: &fakeStore{job: &store.JobItem{
				ID:          "JOB1",
				PosterEmail: "poster@example.com",
				EmailOption: "hide",
				Status:      store.StatusPublished,
				ExpiresAt:   past,
			}},
			body: `{"kind":"job","id":"JOB1","email":"alice@example.com","message":"Hello, is this still open?","password":"secret"}`,
		},
		{
			name: "expired market",
			st: &fakeStore{market: &store.MarketItem{
				ID:          "M1",
				PosterEmail: "poster@example.com",
				EmailOption: "hide",
				Status:      store.StatusPublished,
				ExpiresAt:   past,
			}},
			body: `{"kind":"market","id":"M1","email":"alice@example.com","message":"Hello, is this still available?","password":"secret"}`,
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
