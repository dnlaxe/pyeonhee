package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func postManageRoute(a *App, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)
	return rec
}

func TestManageListingReturnsStatusByKind(t *testing.T) {
	t.Parallel()
	const token = "secret-manage-token"
	hash := hashManageToken(token)
	future := time.Now().Add(24 * time.Hour).Unix()

	tests := []struct {
		name      string
		st        *fakeStore
		body      string
		wantKind  store.EntityType
		wantID    string
		wantTitle string
		wantPin   bool
	}{
		{
			name:      "job",
			st:        &fakeStore{job: &store.WorkItem{ID: "JOB1", Title: "Go Engineer", Status: store.StatusPublished, Pinned: true, PinnedUntil: future, CreatedAt: "2026-12-01T00:00:00Z", ExpiresAt: future, ManageTokenHash: hash}},
			body:      `{"kind":"work","id":"JOB1","token":"secret-manage-token"}`,
			wantKind:  "work",
			wantID:    "JOB1",
			wantTitle: "Go Engineer",
			wantPin:   true,
		},
		{
			name:      "market",
			st:        &fakeStore{market: &store.ForSaleItem{ID: "M1", Title: "IKEA Desk", Status: store.StatusPublished, CreatedAt: "2026-12-01T00:00:00Z", ExpiresAt: future, ManageTokenHash: hash}},
			body:      `{"kind":"for-sale","id":"M1","token":"secret-manage-token"}`,
			wantKind:  "for-sale",
			wantID:    "M1",
			wantTitle: "IKEA Desk",
			wantPin:   false,
		},
		{
			name:      "service",
			st:        &fakeStore{service: &store.ServiceItem{ID: "S1", Company: "Seoul Dental", Status: store.StatusPublished, CreatedAt: "2026-12-01T00:00:00Z", ExpiresAt: future, ManageTokenHash: hash}},
			body:      `{"kind":"service","id":"S1","token":"secret-manage-token"}`,
			wantKind:  "service",
			wantID:    "S1",
			wantTitle: "Seoul Dental",
			wantPin:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postManageRoute(mustNewApp(t, Config{Store: tt.st}), "/api/listings/manage", tt.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
			}
			var resp manageListingResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if resp.Kind != tt.wantKind || resp.ID != tt.wantID || resp.Title != tt.wantTitle ||
				resp.Status != store.StatusPublished || resp.Pinned != tt.wantPin ||
				resp.CreatedAt != "2026-12-01T00:00:00Z" {
				t.Fatalf("resp = %+v", resp)
			}
		})
	}
}

func TestManageListingLifecycleStates(t *testing.T) {
	t.Parallel()
	const token = "secret-manage-token"
	hash := hashManageToken(token)
	past := time.Now().Add(-time.Hour).Unix()
	future := time.Now().Add(time.Hour).Unix()

	t.Run("expired listing", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "JOB1", Title: "Old Job", Status: store.StatusPublished, ExpiresAt: past, ManageTokenHash: hash}}
		rec := postManageRoute(mustNewApp(t, Config{Store: st}), "/api/listings/manage", `{"kind":"work","id":"JOB1","token":"secret-manage-token"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
		}
		var resp manageListingResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Status != "expired" {
			t.Fatalf("status = %q, want expired", resp.Status)
		}
	})

	t.Run("removed listing", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "JOB1", Title: "Gone Job", Status: store.StatusRemoved, ManageTokenHash: hash}}
		rec := postManageRoute(mustNewApp(t, Config{Store: st}), "/api/listings/manage", `{"kind":"work","id":"JOB1","token":"secret-manage-token"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
		}
		var resp manageListingResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Status != store.StatusRemoved {
			t.Fatalf("resp = %+v", resp)
		}
	})

	t.Run("works when posting is paused", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "JOB1", Title: "Live Job", Status: store.StatusPublished, ExpiresAt: future, ManageTokenHash: hash}}
		rec := postManageRoute(mustNewApp(t, Config{Store: st, PostingPaused: true}), "/api/listings/manage", `{"kind":"work","id":"JOB1","token":"secret-manage-token"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body = %q", rec.Code, rec.Body.String())
		}
	})
}

func TestManageListingRejectsInvalidRequests(t *testing.T) {
	t.Parallel()
	hash := hashManageToken("good-token")

	tests := []struct {
		name     string
		st       *fakeStore
		body     string
		wantCode int
	}{
		{"bad json", &fakeStore{}, `{`, http.StatusBadRequest},
		{"unknown field", &fakeStore{}, `{"kind":"work","id":"J1","token":"t","extra":1}`, http.StatusBadRequest},
		{"missing id", &fakeStore{}, `{"kind":"work","id":"","token":"t"}`, http.StatusBadRequest},
		{"missing token", &fakeStore{}, `{"kind":"work","id":"J1","token":""}`, http.StatusBadRequest},
		{"invalid kind", &fakeStore{}, `{"kind":"other","id":"J1","token":"t"}`, http.StatusBadRequest},
		{"not found", &fakeStore{}, `{"kind":"work","id":"J1","token":"good-token"}`, http.StatusNotFound},
		{"pending draft", &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusPending, ManageTokenHash: hash}}, `{"kind":"work","id":"J1","token":"good-token"}`, http.StatusNotFound},
		{"legacy empty hash", &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusPublished}}, `{"kind":"work","id":"J1","token":"good-token"}`, http.StatusNotFound},
		{"wrong token", &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusPublished, ManageTokenHash: hash}}, `{"kind":"work","id":"J1","token":"wrong-token"}`, http.StatusNotFound},
	}

	for _, path := range []string{"/api/listings/manage", "/api/listings/takedown"} {
		for _, tt := range tests {
			t.Run(path+"/"+tt.name, func(t *testing.T) {
				rec := postManageRoute(mustNewApp(t, Config{Store: tt.st}), path, tt.body)
				if rec.Code != tt.wantCode {
					t.Fatalf("status = %d, want %d, body = %q", rec.Code, tt.wantCode, rec.Body.String())
				}
				if tt.st.removeCalls != 0 {
					t.Fatalf("removeCalls = %d, want 0", tt.st.removeCalls)
				}
			})
		}
	}
}

func TestTakedownListingRemovesByKind(t *testing.T) {
	t.Parallel()
	const token = "secret-manage-token"
	hash := hashManageToken(token)
	future := time.Now().Add(24 * time.Hour).Unix()

	tests := []struct {
		name       string
		st         *fakeStore
		body       string
		wantPK     string
		wantPhotos []string
		getPath    string
	}{
		{
			name:       "job",
			st:         &fakeStore{job: &store.WorkItem{ID: "JOB1", Title: "Dev", Logo: "media/job.png", Status: store.StatusPublished, ExpiresAt: future, ManageTokenHash: hash}},
			body:       `{"kind":"work","id":"JOB1","token":"secret-manage-token"}`,
			wantPK:     store.WorkPK("JOB1"),
			wantPhotos: []string{"media/job.png"},
			getPath:    "/api/work/JOB1",
		},
		{
			name:       "market",
			st:         &fakeStore{market: &store.ForSaleItem{ID: "M1", Title: "Desk", Images: []string{"media/a.jpg", "media/b.jpg"}, Status: store.StatusPublished, ExpiresAt: future, ManageTokenHash: hash}},
			body:       `{"kind":"for-sale","id":"M1","token":"secret-manage-token"}`,
			wantPK:     store.ForSalePK("M1"),
			wantPhotos: []string{"media/a.jpg", "media/b.jpg"},
			getPath:    "/api/for-sale/M1",
		},
		{
			name:       "service",
			st:         &fakeStore{service: &store.ServiceItem{ID: "S1", Company: "Clinic", Logo: "media/svc.webp", Status: store.StatusPublished, ExpiresAt: future, ManageTokenHash: hash}},
			body:       `{"kind":"service","id":"S1","token":"secret-manage-token"}`,
			wantPK:     store.ServicePK("S1"),
			wantPhotos: []string{"media/svc.webp"},
			getPath:    "/api/services/S1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			photos := &fakePhotoStore{}
			a := mustNewApp(t, Config{Store: tt.st, Photos: photos})
			beforeReq := httptest.NewRequest(http.MethodGet, tt.getPath, nil)
			beforeRec := httptest.NewRecorder()
			a.NewRouter().ServeHTTP(beforeRec, beforeReq)
			if beforeRec.Code != http.StatusOK {
				t.Fatalf("GET %s before takedown = %d, want 200", tt.getPath, beforeRec.Code)
			}

			before := time.Now()
			rec := postManageRoute(a, "/api/listings/takedown", tt.body)
			after := time.Now()

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"status":"removed"`) {
				t.Fatalf("body = %q, want removed status", rec.Body.String())
			}
			if tt.st.removeCalls != 1 || tt.st.removedPK != tt.wantPK || tt.st.removedHash != hash {
				t.Fatalf("Remove calls=%d pk=%q hash=%q", tt.st.removeCalls, tt.st.removedPK, tt.st.removedHash)
			}
			if !slices.Equal(photos.deleted, tt.wantPhotos) {
				t.Fatalf("deleted photos = %v, want %v", photos.deleted, tt.wantPhotos)
			}
			if _, err := time.Parse(time.RFC3339, tt.st.removedAt); err != nil {
				t.Fatalf("removedAt %q not RFC3339: %v", tt.st.removedAt, err)
			}
			minTTL := before.Add(store.RemovedTTL).Unix()
			maxTTL := after.Add(store.RemovedTTL).Unix()
			if tt.st.removedTTL < minTTL || tt.st.removedTTL > maxTTL {
				t.Fatalf("removedTTL = %d, want in [%d, %d]", tt.st.removedTTL, minTTL, maxTTL)
			}

			getReq := httptest.NewRequest(http.MethodGet, tt.getPath, nil)
			getRec := httptest.NewRecorder()
			a.NewRouter().ServeHTTP(getRec, getReq)
			if getRec.Code != http.StatusNotFound {
				t.Fatalf("GET %s after takedown = %d, want 404", tt.getPath, getRec.Code)
			}
		})
	}
}

func TestTakedownListingEdgeCases(t *testing.T) {
	t.Parallel()
	hash := hashManageToken("good-token")
	future := time.Now().Add(time.Hour).Unix()
	past := time.Now().Add(-time.Hour).Unix()

	t.Run("idempotent when already removed", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusRemoved, ManageTokenHash: hash}}
		rec := postManageRoute(mustNewApp(t, Config{Store: st}), "/api/listings/takedown", `{"kind":"work","id":"J1","token":"good-token"}`)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"removed"`) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if st.removeCalls != 0 {
			t.Fatalf("removeCalls = %d, want 0", st.removeCalls)
		}
	})

	t.Run("expired listing returns 409", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusPublished, ExpiresAt: past, ManageTokenHash: hash}}
		rec := postManageRoute(mustNewApp(t, Config{Store: st}), "/api/listings/takedown", `{"kind":"work","id":"J1","token":"good-token"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409, body = %q", rec.Code, rec.Body.String())
		}
		if st.removeCalls != 0 {
			t.Fatalf("removeCalls = %d, want 0", st.removeCalls)
		}
	})

	t.Run("works when posting is paused", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusPublished, ExpiresAt: future, ManageTokenHash: hash}}
		rec := postManageRoute(mustNewApp(t, Config{Store: st, PostingPaused: true}), "/api/listings/takedown", `{"kind":"work","id":"J1","token":"good-token"}`)
		if rec.Code != http.StatusOK || st.removeCalls != 1 {
			t.Fatalf("status=%d removeCalls=%d body=%q", rec.Code, st.removeCalls, rec.Body.String())
		}
	})

	t.Run("ErrNotPublished maps to 409", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusPublished, ExpiresAt: future, ManageTokenHash: hash}, removeErr: store.ErrNotPublished}
		rec := postManageRoute(mustNewApp(t, Config{Store: st}), "/api/listings/takedown", `{"kind":"work","id":"J1","token":"good-token"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409, body = %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("store error maps to 500", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "J1", Status: store.StatusPublished, ExpiresAt: future, ManageTokenHash: hash}, removeErr: errors.New("dynamo down")}
		rec := postManageRoute(mustNewApp(t, Config{Store: st}), "/api/listings/takedown", `{"kind":"work","id":"J1","token":"good-token"}`)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500, body = %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("photo delete error still completes takedown for all photos", func(t *testing.T) {
		st := &fakeStore{market: &store.ForSaleItem{
			ID:              "M1",
			Images:          []string{"media/a.jpg", "media/b.jpg"},
			Status:          store.StatusPublished,
			ExpiresAt:       future,
			ManageTokenHash: hash,
		}}
		photos := &fakePhotoStore{deleteErr: errors.New("s3 down")}
		rec := postManageRoute(mustNewApp(t, Config{Store: st, Photos: photos}), "/api/listings/takedown", `{"kind":"for-sale","id":"M1","token":"good-token"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body = %q", rec.Code, rec.Body.String())
		}
		if !slices.Equal(photos.deleted, []string{"media/a.jpg", "media/b.jpg"}) {
			t.Fatalf("deleted = %v, want all photos attempted", photos.deleted)
		}
	})

	t.Run("store error skips photo deletion", func(t *testing.T) {
		st := &fakeStore{
			job:       &store.WorkItem{ID: "J1", Logo: "media/logo.png", Status: store.StatusPublished, ExpiresAt: future, ManageTokenHash: hash},
			removeErr: errors.New("dynamo down"),
		}
		photos := &fakePhotoStore{}
		rec := postManageRoute(mustNewApp(t, Config{Store: st, Photos: photos}), "/api/listings/takedown", `{"kind":"work","id":"J1","token":"good-token"}`)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500, body = %q", rec.Code, rec.Body.String())
		}
		if len(photos.deleted) != 0 {
			t.Fatalf("deleted = %v, want none", photos.deleted)
		}
	})
}
