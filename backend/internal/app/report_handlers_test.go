package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/notify"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type fakeNotifier struct {
	alert notify.ReportAlert
	calls int
	err   error
}

func (f *fakeNotifier) NotifyReport(_ context.Context, alert notify.ReportAlert) error {
	f.calls++
	f.alert = alert
	return f.err
}

func postReport(t *testing.T, st *fakeStore, body string) *httptest.ResponseRecorder {
	t.Helper()
	a := mustNewApp(t, Config{
		Store:    st,
		BotCheck: botcheck.Mock{Password: "secret"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/report", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)
	return rec
}

func TestReportValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		body     string
		wantKeys []string
	}{
		{
			name:     "missing email with valid message",
			body:     `{"kind":"work","id":"JOB1","email":"","message":"This looks misleading.","botCheckToken":"secret"}`,
			wantKeys: []string{"email"},
		},
		{
			name:     "invalid email format",
			body:     `{"kind":"work","id":"JOB1","email":"not-an-email","message":"This looks misleading.","botCheckToken":"secret"}`,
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
			body:     `{"kind":"work","id":"JOB1","email":"` + strings.Repeat("a", maxEmailLength) + `@b.co","message":"This looks misleading.","botCheckToken":"secret"}`,
			wantKeys: []string{"email"},
		},
		{
			name:     "message too short",
			body:     `{"kind":"work","id":"JOB1","email":"alice@example.com","message":"scam","botCheckToken":"secret"}`,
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
			rec := postReport(t, &fakeStore{}, tt.body)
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

func TestReportBotCheckFailed(t *testing.T) {
	t.Parallel()
	rec := postReport(t, &fakeStore{}, `{"kind":"work","id":"JOB1","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"wrong"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestReportSuccessForAllKinds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		kind      store.EntityType
		id        string
		store     *fakeStore
		wantTitle string
	}{
		{
			name: "work",
			kind: "work",
			id:   "J1",
			store: &fakeStore{job: &store.WorkItem{
				ID:     "J1",
				Title:  "English Teacher",
				Status: store.StatusPublished,
			}},
			wantTitle: "English Teacher",
		},
		{
			name: "for-sale",
			kind: "for-sale",
			id:   "M1",
			store: &fakeStore{market: &store.ForSaleItem{
				ID:     "M1",
				Title:  "Used Bike",
				Status: store.StatusPublished,
			}},
			wantTitle: "Used Bike",
		},
		{
			name: "service",
			kind: "service",
			id:   "S1",
			store: &fakeStore{service: &store.ServiceItem{
				ID:      "S1",
				Company: "Visa Help Co",
				Status:  store.StatusPublished,
			}},
			wantTitle: "Visa Help Co",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"kind":"` + string(tt.kind) + `","id":"` + tt.id + `","email":" alice@example.com ","message":" This listing looks like a scam. ","botCheckToken":"secret"}`
			rec := postReport(t, tt.store, body)
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want %d, body = %q", rec.Code, http.StatusCreated, rec.Body.String())
			}

			var resp map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if resp["id"] == "" || resp["status"] != "received" {
				t.Fatalf("resp = %v", resp)
			}

			saved := tt.store.report
			if saved == nil {
				t.Fatal("expected report to be saved")
			}
			if saved.PK != store.ReportPartitionKey {
				t.Fatalf("PK = %q, want %q", saved.PK, store.ReportPartitionKey)
			}
			if saved.SK != store.ReportSK(saved.CreatedAt, saved.ID) {
				t.Fatalf("SK = %q, want %q", saved.SK, store.ReportSK(saved.CreatedAt, saved.ID))
			}
			if saved.EntityType != store.EntityReport || saved.Status != store.ReportStatusOpen {
				t.Fatalf("saved = %+v", saved)
			}
			if saved.ListingKind != tt.kind || saved.ListingID != tt.id || saved.ListingTitle != tt.wantTitle {
				t.Fatalf("listing fields = %+v", saved)
			}
			if saved.ReporterEmail != "alice@example.com" || saved.Message != "This listing looks like a scam." {
				t.Fatalf("reporter fields = %+v", saved)
			}
		})
	}
}

func TestReportErrors(t *testing.T) {
	t.Parallel()
	t.Run("missing listing", func(t *testing.T) {
		rec := postReport(t, &fakeStore{}, `{"kind":"work","id":"MISSING","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"secret"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("unpublished listing", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "J1", Title: "Draft", Status: store.StatusPending}}
		rec := postReport(t, st, `{"kind":"work","id":"J1","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"secret"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("expired listings", func(t *testing.T) {
		past := time.Now().Add(-time.Minute).Unix()
		cases := []struct {
			kind string
			id   string
			st   *fakeStore
		}{
			{"work", "J1", &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusPublished, ExpiresAt: past}}},
			{"for-sale", "M1", &fakeStore{market: &store.ForSaleItem{ID: "M1", Status: store.StatusPublished, ExpiresAt: past}}},
			{"service", "S1", &fakeStore{service: &store.ServiceItem{ID: "S1", Status: store.StatusPublished, ExpiresAt: past}}},
		}
		for _, tc := range cases {
			t.Run(tc.kind, func(t *testing.T) {
				body := `{"kind":"` + tc.kind + `","id":"` + tc.id + `","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"secret"}`
				rec := postReport(t, tc.st, body)
				if rec.Code != http.StatusNotFound {
					t.Fatalf("status = %d, want 404", rec.Code)
				}
				if tc.st.report != nil {
					t.Fatal("report should not be saved for expired listing")
				}
			})
		}
	})

	t.Run("invalid kind", func(t *testing.T) {
		rec := postReport(t, &fakeStore{}, `{"kind":"other","id":"X1","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"secret"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("oversized body", func(t *testing.T) {
		body := `{"message":"` + strings.Repeat("a", maxListingBodyBytes+1) + `"}`
		rec := postReport(t, &fakeStore{}, body)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
		}
	})

	t.Run("store error", func(t *testing.T) {
		st := &fakeStore{
			job:       &store.WorkItem{ID: "J1", Title: "Teacher", Status: store.StatusPublished},
			reportErr: errors.New("ddb down"),
		}
		rec := postReport(t, st, `{"kind":"work","id":"J1","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"secret"}`)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})
}

func TestReportNotifiesAlerts(t *testing.T) {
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
			name:      "job",
			kind:      store.EntityWork,
			id:        "J1",
			st:        &fakeStore{job: &store.WorkItem{ID: "J1", Title: "English Teacher", Status: store.StatusPublished}},
			wantTitle: "English Teacher",
			wantURL:   "https://pyeonhee.com/work/J1",
		},
		{
			name:      "market",
			kind:      store.EntityForSale,
			id:        "M1",
			st:        &fakeStore{market: &store.ForSaleItem{ID: "M1", Title: "Used Bike", Status: store.StatusPublished}},
			wantTitle: "Used Bike",
			wantURL:   "https://pyeonhee.com/for-sale/M1",
		},
		{
			name:      "service",
			kind:      store.EntityService,
			id:        "S1",
			st:        &fakeStore{service: &store.ServiceItem{ID: "S1", Company: "Visa Help Co", Status: store.StatusPublished}},
			wantTitle: "Visa Help Co",
			wantURL:   "https://pyeonhee.com/services/S1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n := &fakeNotifier{}
			a := mustNewApp(t, Config{
				Store:    tt.st,
				BotCheck: botcheck.Mock{Password: "secret"},
				Notifier: n,
				SiteURL:  "https://pyeonhee.com/",
			})
			body := `{"kind":"` + string(tt.kind) + `","id":"` + tt.id + `","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"secret"}`
			req := httptest.NewRequest(http.MethodPost, "/api/report", strings.NewReader(body))
			rec := httptest.NewRecorder()
			a.NewRouter().ServeHTTP(rec, req)

			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201", rec.Code)
			}
			if n.calls != 1 {
				t.Fatalf("NotifyReport calls = %d, want 1", n.calls)
			}
			if n.alert.ReportID == "" || n.alert.ListingKind != string(tt.kind) || n.alert.ListingID != tt.id ||
				n.alert.ListingTitle != tt.wantTitle || n.alert.ListingURL != tt.wantURL ||
				n.alert.ReporterEmail != "alice@example.com" || n.alert.Message != "This listing looks like a scam." {
				t.Fatalf("alert = %+v", n.alert)
			}
		})
	}
}

func TestReportNotifierErrorStillReturnsCreated(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	n := &fakeNotifier{err: errors.New("sns down")}
	st := &fakeStore{job: &store.WorkItem{ID: "J1", Title: "Teacher", Status: store.StatusPublished}}
	a := mustNewApp(t, Config{
		Store:    st,
		BotCheck: botcheck.Mock{Password: "secret"},
		Notifier: n,
		Logger:   slog.New(slog.NewTextHandler(&logs, nil)),
	})
	body := `{"kind":"work","id":"J1","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"secret"}`
	req := httptest.NewRequest(http.MethodPost, "/api/report", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if n.calls != 1 {
		t.Fatalf("NotifyReport calls = %d, want 1", n.calls)
	}
	if !strings.Contains(logs.String(), "notify report failed") {
		t.Fatalf("expected error log, got %q", logs.String())
	}
}

func TestReportStoreErrorSkipsNotify(t *testing.T) {
	t.Parallel()
	n := &fakeNotifier{}
	st := &fakeStore{
		job:       &store.WorkItem{ID: "J1", Title: "Teacher", Status: store.StatusPublished},
		reportErr: errors.New("ddb down"),
	}
	a := mustNewApp(t, Config{
		Store:    st,
		BotCheck: botcheck.Mock{Password: "secret"},
		Notifier: n,
	})
	body := `{"kind":"work","id":"J1","email":"alice@example.com","message":"This listing looks like a scam.","botCheckToken":"secret"}`
	req := httptest.NewRequest(http.MethodPost, "/api/report", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if n.calls != 0 {
		t.Fatalf("NotifyReport calls = %d, want 0", n.calls)
	}
}
