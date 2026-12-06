package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type fakeStore struct {
	Store
	listings    store.PublishedListings
	listingsErr error

	job       *store.JobItem
	market    *store.MarketItem
	service   *store.ServiceItem
	report    *store.ReportItem
	reportErr error

	orderErr    error
	orderJobID  string
	orderPrevID string
	orderID     string
	orderAmount int64

	publishErr      error
	published       bool
	publishedKey    string
	publishedExpiry store.PublishParams

	removeErr   error
	removedPK   string
	removedHash string
	removedAt   string
	removedTTL  int64
	removeCalls int
}

func (f *fakeStore) ListPublishedListings(_ context.Context) (store.PublishedListings, error) {
	if f.listingsErr != nil {
		return store.PublishedListings{}, f.listingsErr
	}
	return f.listings, nil
}

func (f *fakeStore) GetJob(_ context.Context, _ string) (store.JobItem, error) {
	if f.job == nil {
		return store.JobItem{}, store.ErrNotFound
	}
	return *f.job, nil
}

func (f *fakeStore) PutJob(_ context.Context, item store.JobItem) error {
	f.job = &item
	return nil
}

func (f *fakeStore) GetMarket(_ context.Context, _ string) (store.MarketItem, error) {
	if f.market == nil {
		return store.MarketItem{}, store.ErrNotFound
	}
	return *f.market, nil
}

func (f *fakeStore) PutMarket(_ context.Context, item store.MarketItem) error {
	f.market = &item
	return nil
}

func (f *fakeStore) GetService(_ context.Context, _ string) (store.ServiceItem, error) {
	if f.service == nil {
		return store.ServiceItem{}, store.ErrNotFound
	}
	return *f.service, nil
}

func (f *fakeStore) PutService(_ context.Context, item store.ServiceItem) error {
	f.service = &item
	return nil
}

func (f *fakeStore) PutReport(_ context.Context, item store.ReportItem) error {
	if f.reportErr != nil {
		return f.reportErr
	}
	f.report = &item
	return nil
}

func (f *fakeStore) SetOrder(_ context.Context, pk, prevOrderID, orderID string, amount int64) error {
	f.orderJobID, f.orderPrevID, f.orderID, f.orderAmount = pk, prevOrderID, orderID, amount
	if f.orderErr != nil {
		return f.orderErr
	}
	switch {
	case f.job != nil && pk == store.JobPK(f.job.ID):
		if f.job.Status != store.StatusPending || !f.job.Pinned || f.job.OrderID != prevOrderID {
			return store.ErrNotPending
		}
		f.job.OrderID, f.job.Amount = orderID, amount
	case f.market != nil && pk == store.MarketPK(f.market.ID):
		if f.market.Status != store.StatusPending || !f.market.Pinned || f.market.OrderID != prevOrderID {
			return store.ErrNotPending
		}
		f.market.OrderID, f.market.Amount = orderID, amount
	case f.service != nil && pk == store.ServicePK(f.service.ID):
		if f.service.Status != store.StatusPending || !f.service.Pinned || f.service.OrderID != prevOrderID {
			return store.ErrNotPending
		}
		f.service.OrderID, f.service.Amount = orderID, amount
	}
	return nil
}

func (f *fakeStore) Publish(_ context.Context, pk, orderID, paymentKey string, exp store.PublishParams) error {
	if f.publishErr != nil {
		return f.publishErr
	}
	switch {
	case f.job != nil && pk == store.JobPK(f.job.ID):
		if f.job.Status != store.StatusPending || f.job.OrderID != orderID {
			return store.ErrNotPending
		}
		f.job.Status, f.job.PaymentKey = store.StatusPublished, paymentKey
		f.job.ExpiresAt, f.job.PinnedUntil, f.job.TTL = exp.ExpiresAt, exp.PinnedUntil, exp.TTL
		f.job.ManageTokenHash = exp.ManageTokenHash
	case f.market != nil && pk == store.MarketPK(f.market.ID):
		if f.market.Status != store.StatusPending || f.market.OrderID != orderID {
			return store.ErrNotPending
		}
		f.market.Status, f.market.PaymentKey = store.StatusPublished, paymentKey
		f.market.ExpiresAt, f.market.PinnedUntil, f.market.TTL = exp.ExpiresAt, exp.PinnedUntil, exp.TTL
		f.market.ManageTokenHash = exp.ManageTokenHash
	case f.service != nil && pk == store.ServicePK(f.service.ID):
		if f.service.Status != store.StatusPending || f.service.OrderID != orderID {
			return store.ErrNotPending
		}
		f.service.Status, f.service.PaymentKey = store.StatusPublished, paymentKey
		f.service.ExpiresAt, f.service.PinnedUntil, f.service.TTL = exp.ExpiresAt, exp.PinnedUntil, exp.TTL
		f.service.ManageTokenHash = exp.ManageTokenHash
	}
	f.published, f.publishedKey, f.publishedExpiry = true, paymentKey, exp
	return nil
}

func (f *fakeStore) PublishFree(_ context.Context, pk string, exp store.PublishParams) error {
	if f.publishErr != nil {
		return f.publishErr
	}
	switch {
	case f.job != nil && pk == store.JobPK(f.job.ID):
		if f.job.Status != store.StatusPending || f.job.Pinned {
			return store.ErrNotPending
		}
		f.job.Status = store.StatusPublished
		f.job.ExpiresAt, f.job.TTL = exp.ExpiresAt, exp.TTL
		f.job.ManageTokenHash = exp.ManageTokenHash
	case f.market != nil && pk == store.MarketPK(f.market.ID):
		if f.market.Status != store.StatusPending || f.market.Pinned {
			return store.ErrNotPending
		}
		f.market.Status = store.StatusPublished
		f.market.ExpiresAt, f.market.TTL = exp.ExpiresAt, exp.TTL
		f.market.ManageTokenHash = exp.ManageTokenHash
	case f.service != nil && pk == store.ServicePK(f.service.ID):
		if f.service.Status != store.StatusPending || f.service.Pinned {
			return store.ErrNotPending
		}
		f.service.Status = store.StatusPublished
		f.service.ExpiresAt, f.service.TTL = exp.ExpiresAt, exp.TTL
		f.service.ManageTokenHash = exp.ManageTokenHash
	}
	f.published, f.publishedExpiry = true, exp
	return nil
}

func (f *fakeStore) Remove(_ context.Context, pk, manageTokenHash, removedAt string, ttl int64) error {
	f.removedPK, f.removedHash, f.removedAt, f.removedTTL = pk, manageTokenHash, removedAt, ttl
	f.removeCalls++
	if f.removeErr != nil {
		return f.removeErr
	}
	if manageTokenHash == "" {
		return store.ErrNotPublished
	}
	switch {
	case f.job != nil && pk == store.JobPK(f.job.ID):
		if f.job.Status != store.StatusPublished || f.job.ManageTokenHash != manageTokenHash {
			return store.ErrNotPublished
		}
		f.job.Status, f.job.RemovedAt, f.job.TTL = store.StatusRemoved, removedAt, ttl
	case f.market != nil && pk == store.MarketPK(f.market.ID):
		if f.market.Status != store.StatusPublished || f.market.ManageTokenHash != manageTokenHash {
			return store.ErrNotPublished
		}
		f.market.Status, f.market.RemovedAt, f.market.TTL = store.StatusRemoved, removedAt, ttl
	case f.service != nil && pk == store.ServicePK(f.service.ID):
		if f.service.Status != store.StatusPublished || f.service.ManageTokenHash != manageTokenHash {
			return store.ErrNotPublished
		}
		f.service.Status, f.service.RemovedAt, f.service.TTL = store.StatusRemoved, removedAt, ttl
	default:
		return store.ErrNotPublished
	}
	return nil
}

func mustNewApp(t *testing.T, cfg Config) *App {
	t.Helper()
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("New() unexpected error: %v", err)
	}
	return a
}

func TestListListings(t *testing.T) {
	a := mustNewApp(t, Config{
		Store: &fakeStore{listings: store.PublishedListings{
			Jobs: []store.JobItem{
				{ID: "j-old", Title: "Old", CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished},
				{ID: "j-pin", Title: "Pinned", Logo: "media/jobs/logo.png", Pinned: true, CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished},
				{ID: "j-new", Title: "New", CreatedAt: "2026-01-02T00:00:00Z", Status: store.StatusPublished},
			},
			Market: []store.MarketItem{
				{ID: "m1", Title: "Bike", Images: []string{"media/market/1.png"}, CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished},
				{ID: "m2", Title: "Chair", Pinned: true, CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished},
			},
			Services: []store.ServiceItem{
				{ID: "s1", Company: "Old Co", CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished},
				{ID: "s-pin", Company: "Pinned Co", Pinned: true, CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished},
				{ID: "s2", Company: "New Co", Logo: "media/services/s2.png", CreatedAt: "2026-01-03T00:00:00Z", Status: store.StatusPublished},
			},
		}},
		MediaBaseURL: "https://cdn.example",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	var resp ListingsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Jobs) != 3 || resp.Jobs[0].ID != "j-pin" || resp.Jobs[1].ID != "j-new" || resp.Jobs[2].ID != "j-old" {
		t.Fatalf("jobs order = %+v", resp.Jobs)
	}
	if resp.Jobs[0].Logo != "https://cdn.example/media/jobs/logo.png" {
		t.Fatalf("job logo = %q", resp.Jobs[0].Logo)
	}
	if len(resp.Market) != 2 || resp.Market[0].ID != "m2" || resp.Market[1].ID != "m1" {
		t.Fatalf("market order = %+v", resp.Market)
	}
	if len(resp.Market[1].Images) != 1 || resp.Market[1].Images[0] != "https://cdn.example/media/market/1.png" {
		t.Fatalf("market images = %+v", resp.Market[1].Images)
	}
	if len(resp.Services) != 3 || resp.Services[0].ID != "s-pin" || resp.Services[1].ID != "s2" || resp.Services[2].ID != "s1" {
		t.Fatalf("services order = %+v", resp.Services)
	}
	if !resp.Services[0].Pinned || resp.Services[1].Pinned {
		t.Fatalf("services pinned = %v %v", resp.Services[0].Pinned, resp.Services[1].Pinned)
	}
	if resp.Services[1].Logo != "https://cdn.example/media/services/s2.png" {
		t.Fatalf("service logo = %q", resp.Services[1].Logo)
	}
}

func TestListListingsEmptyArrays(t *testing.T) {
	a := mustNewApp(t, Config{Store: &fakeStore{}})
	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"jobs":[],"market":[],"services":[]}` {
		t.Fatalf("body = %s", got)
	}
}

func TestListListingsStoreError(t *testing.T) {
	a := mustNewApp(t, Config{Store: &fakeStore{listingsErr: errors.New("boom")}})
	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestListListingsFiltersExpiredAndUnpinsExpiredPins(t *testing.T) {
	past := time.Now().Add(-time.Minute).Unix()
	future := time.Now().Add(time.Hour).Unix()

	a := mustNewApp(t, Config{
		Store: &fakeStore{listings: store.PublishedListings{
			Jobs: []store.JobItem{
				{ID: "j-expired", Title: "Expired", CreatedAt: "2026-01-03T00:00:00Z", Status: store.StatusPublished, ExpiresAt: past},
				{ID: "j-unpinned", Title: "Old Pin", Pinned: true, PinnedUntil: past, CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished, ExpiresAt: future},
				{ID: "j-live", Title: "New", CreatedAt: "2026-01-02T00:00:00Z", Status: store.StatusPublished, ExpiresAt: future},
			},
			Market: []store.MarketItem{
				{ID: "m-expired", Title: "Old Desk", CreatedAt: "2026-01-03T00:00:00Z", Status: store.StatusPublished, ExpiresAt: past},
				{ID: "m-live", Title: "Chair", Pinned: true, PinnedUntil: future, CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished, ExpiresAt: future},
			},
			Services: []store.ServiceItem{
				{ID: "s-expired", Company: "Old Co", CreatedAt: "2026-01-03T00:00:00Z", Status: store.StatusPublished, ExpiresAt: past},
				{ID: "s-unpinned", Company: "Past Pin Co", Pinned: true, PinnedUntil: past, CreatedAt: "2026-01-01T00:00:00Z", Status: store.StatusPublished, ExpiresAt: future},
				{ID: "s-live", Company: "New Co", CreatedAt: "2026-01-02T00:00:00Z", Status: store.StatusPublished, ExpiresAt: future},
			},
		}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	var resp ListingsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Jobs) != 2 || resp.Jobs[0].ID != "j-live" || resp.Jobs[1].ID != "j-unpinned" || resp.Jobs[1].Pinned {
		t.Fatalf("jobs = %+v, want [j-live, j-unpinned(pinned=false)]", resp.Jobs)
	}
	if len(resp.Market) != 1 || resp.Market[0].ID != "m-live" || !resp.Market[0].Pinned {
		t.Fatalf("market = %+v, want [m-live(pinned=true)]", resp.Market)
	}
	if len(resp.Services) != 2 || resp.Services[0].ID != "s-live" || resp.Services[1].ID != "s-unpinned" || resp.Services[1].Pinned {
		t.Fatalf("services = %+v, want [s-live, s-unpinned(pinned=false)]", resp.Services)
	}
}

func TestGetListingExpiredReturnsNotFound(t *testing.T) {
	past := time.Now().Add(-time.Minute).Unix()
	tests := []struct {
		name string
		path string
		st   *fakeStore
	}{
		{"job", "/api/jobs/J1", &fakeStore{job: &store.JobItem{ID: "J1", Status: store.StatusPublished, ExpiresAt: past}}},
		{"market", "/api/market/M1", &fakeStore{market: &store.MarketItem{ID: "M1", Status: store.StatusPublished, ExpiresAt: past}}},
		{"service", "/api/services/S1", &fakeStore{service: &store.ServiceItem{ID: "S1", Status: store.StatusPublished, ExpiresAt: past}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := mustNewApp(t, Config{Store: tt.st})
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			a.NewRouter().ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404, body = %q", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestGetListingUnpinsAfterPinnedUntil(t *testing.T) {
	past := time.Now().Add(-time.Minute).Unix()
	future := time.Now().Add(time.Hour).Unix()

	tests := []struct {
		name       string
		path       string
		st         *fakeStore
		wantPinned bool
	}{
		{
			name:       "job pin expired",
			path:       "/api/jobs/J1",
			st:         &fakeStore{job: &store.JobItem{ID: "J1", Pinned: true, PinnedUntil: past, Status: store.StatusPublished, ExpiresAt: future}},
			wantPinned: false,
		},
		{
			name:       "job pin active",
			path:       "/api/jobs/J1",
			st:         &fakeStore{job: &store.JobItem{ID: "J1", Pinned: true, PinnedUntil: future, Status: store.StatusPublished, ExpiresAt: future}},
			wantPinned: true,
		},
		{
			name:       "market pin expired",
			path:       "/api/market/M1",
			st:         &fakeStore{market: &store.MarketItem{ID: "M1", Pinned: true, PinnedUntil: past, Status: store.StatusPublished, ExpiresAt: future}},
			wantPinned: false,
		},
		{
			name:       "service pin expired",
			path:       "/api/services/S1",
			st:         &fakeStore{service: &store.ServiceItem{ID: "S1", Pinned: true, PinnedUntil: past, Status: store.StatusPublished, ExpiresAt: future}},
			wantPinned: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := mustNewApp(t, Config{Store: tt.st})
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			a.NewRouter().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
			}
			var resp struct {
				Pinned bool `json:"pinned"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if resp.Pinned != tt.wantPinned {
				t.Fatalf("pinned = %v, want %v", resp.Pinned, tt.wantPinned)
			}
		})
	}
}

func TestGetService(t *testing.T) {
	a := mustNewApp(t, Config{
		Store: &fakeStore{service: &store.ServiceItem{
			ID:        "svc1",
			Company:   "Visa Help",
			Location:  "Seoul",
			Logo:      "media/services/logo.png",
			Blurb:     "We help with visas.",
			Contact:   "hi@example.com",
			KakaoTalk: "immikorea",
			WhatsApp:  "+82-10-1234-5678",
			Instagram: "@visahelp",
			Tags:      []string{"Visa & Legal"},
			Status:    store.StatusPublished,
			CreatedAt: "2026-01-02T00:00:00Z",
		}},
		MediaBaseURL: "https://cdn.example",
	})
	req := httptest.NewRequest(http.MethodGet, "/api/services/svc1", nil)
	rec := httptest.NewRecorder()

	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var resp ServiceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Company != "Visa Help" || resp.Logo != "https://cdn.example/media/services/logo.png" {
		t.Fatalf("resp = %+v", resp)
	}
	if resp.KakaoTalk != "immikorea" || resp.WhatsApp != "+82-10-1234-5678" || resp.Instagram != "@visahelp" {
		t.Fatalf("messenger fields = %+v", resp)
	}
}

func TestGetServiceNotFound(t *testing.T) {
	a := mustNewApp(t, Config{Store: &fakeStore{}})
	req := httptest.NewRequest(http.MethodGet, "/api/services/missing", nil)
	rec := httptest.NewRecorder()

	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestGetServiceUnpublished(t *testing.T) {
	a := mustNewApp(t, Config{Store: &fakeStore{service: &store.ServiceItem{
		ID:     "svc1",
		Status: store.StatusPending,
	}}})
	req := httptest.NewRequest(http.MethodGet, "/api/services/svc1", nil)
	rec := httptest.NewRecorder()

	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestUnknownRouteNotFound(t *testing.T) {
	a := mustNewApp(t, Config{Store: &fakeStore{}})
	req := httptest.NewRequest(http.MethodGet, "/nope", nil)
	rec := httptest.NewRecorder()

	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestCreateListingRejectsOversizedBody(t *testing.T) {
	a := mustNewApp(t, Config{Store: &fakeStore{}})
	router := a.NewRouter()

	for _, path := range []string{"/api/jobs", "/api/market", "/api/services"} {
		t.Run(path, func(t *testing.T) {
			body := `{"description":"` + strings.Repeat("a", maxListingBodyBytes+1) + `"}`
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("status = %d, want %d, body = %q", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
			}
		})
	}
}

type fakePhotoStore struct {
	next       int
	presigned  []photo.Spec
	checkErr   error
	checked    []string
	promoteErr error
	promoted   []string
}

func (f *fakePhotoStore) PresignUpload(_ context.Context, spec photo.Spec) (string, photo.Upload, error) {
	f.next++
	f.presigned = append(f.presigned, spec)
	ext, _ := spec.Validate()
	key := photo.MediaPrefix + "p" + string(rune('0'+f.next)) + "." + ext
	return key, photo.Upload{Key: key, UploadURL: "https://s3.example/tmp/" + key}, nil
}

func (f *fakePhotoStore) CheckUpload(_ context.Context, mediaKey string) error {
	f.checked = append(f.checked, mediaKey)
	return f.checkErr
}

func (f *fakePhotoStore) Promote(_ context.Context, mediaKey string) error {
	f.promoted = append(f.promoted, mediaKey)
	return f.promoteErr
}

func TestCreateMarketPresignsPhotosOnce(t *testing.T) {
	st := &fakeStore{}
	photos := &fakePhotoStore{}
	a := mustNewApp(t, Config{
		Store:    st,
		BotCheck: botcheck.Mock{Password: "secret"},
		Photos:   photos,
	})

	body := `{
		"email":"seller@example.com",
		"emailOption":"hide",
		"title":"IKEA Desk",
		"location":"Seoul",
		"category":"Furniture",
		"price":"50000",
		"description":"` + strings.Repeat("a", minBodyLength) + `",
		"images":[
			{"contentType":"image/jpeg","contentLength":1000},
			{"contentType":"image/png","contentLength":2000}
		],
		"password":"secret"
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/market", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	var resp createListingResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID == "" || len(resp.Uploads) != 2 {
		t.Fatalf("resp = %+v", resp)
	}
	if st.market == nil || len(st.market.Images) != 2 || st.market.Images[0] != resp.Uploads[0].Key {
		t.Fatalf("saved market = %+v", st.market)
	}
	if st.market.TTL == 0 {
		t.Fatal("expected pending market TTL to be set")
	}
}

func TestCreateMarketRejectsListingType(t *testing.T) {
	st := &fakeStore{}
	a := mustNewApp(t, Config{
		Store:    st,
		BotCheck: botcheck.Mock{Password: "secret"},
	})

	body := `{
		"email":"seller@example.com",
		"emailOption":"hide",
		"title":"IKEA Desk",
		"location":"Seoul",
		"listingType":"Selling",
		"category":"Furniture",
		"price":"50000",
		"description":"` + strings.Repeat("a", minBodyLength) + `",
		"password":"secret"
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/market", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestCreateServiceContacts(t *testing.T) {
	t.Run("creates service with messenger contacts only", func(t *testing.T) {
		st := &fakeStore{}
		a := mustNewApp(t, Config{
			Store:    st,
			BotCheck: botcheck.Mock{Password: "secret"},
		})

		body := `{
			"email":"  owner@example.com  ",
			"company":"Seoul Dental",
			"category":"Dental",
			"location":"Gangnam",
			"kakaoTalk":"  seouldental  ",
			"whatsApp":" +82-10-1234-5678 ",
			"instagram":" @seouldental ",
			"message":"` + strings.Repeat("a", minBodyLength) + `",
			"password":"secret"
		}`

		req := httptest.NewRequest(http.MethodPost, "/api/services", strings.NewReader(body))
		rec := httptest.NewRecorder()
		a.NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
		}
		if st.service == nil || st.service.PosterEmail != "owner@example.com" ||
			st.service.Contact != "" ||
			st.service.KakaoTalk != "seouldental" ||
			st.service.WhatsApp != "+82-10-1234-5678" ||
			st.service.Instagram != "@seouldental" ||
			st.service.Pinned {
			t.Fatalf("saved service = %+v", st.service)
		}
	})

	t.Run("creates pinned service", func(t *testing.T) {
		st := &fakeStore{}
		a := mustNewApp(t, Config{
			Store:       st,
			Payments:    payment.Mock{},
			BotCheck:    botcheck.Mock{Password: "secret"},
			PinsEnabled: true,
		})

		body := `{
			"email":"owner@example.com",
			"company":"Seoul Dental",
			"category":"Dental",
			"location":"Gangnam",
			"kakaoTalk":"seouldental",
			"message":"` + strings.Repeat("a", minBodyLength) + `",
			"pinned":true,
			"password":"secret"
		}`

		req := httptest.NewRequest(http.MethodPost, "/api/services", strings.NewReader(body))
		rec := httptest.NewRecorder()
		a.NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
		}
		if st.service == nil || !st.service.Pinned {
			t.Fatalf("saved service = %+v, want Pinned=true", st.service)
		}
	})

	t.Run("rejects service with no contact methods", func(t *testing.T) {
		a := mustNewApp(t, Config{
			Store:    &fakeStore{},
			BotCheck: botcheck.Mock{Password: "secret"},
		})

		body := `{
			"email":"owner@example.com",
			"company":"Seoul Dental",
			"category":"Dental",
			"location":"Gangnam",
			"message":"` + strings.Repeat("a", minBodyLength) + `",
			"password":"secret"
		}`

		req := httptest.NewRequest(http.MethodPost, "/api/services", strings.NewReader(body))
		rec := httptest.NewRecorder()
		a.NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"contact"`) {
			t.Fatalf("body = %s, want contact error", rec.Body.String())
		}
	})
}

func TestCreateRejectsPinnedWhenPinsDisabled(t *testing.T) {
	desc := strings.Repeat("a", minBodyLength)
	tests := []struct {
		name string
		path string
		body string
	}{
		{
			name: "job",
			path: "/api/jobs",
			body: `{"email":"a@b.co","emailOption":"hide","title":"Teacher","location":"Seoul","employmentType":"Full-Time","track":"Teaching","area":"Hagwon","korean":"No Korean","description":"` + desc + `","pinned":true,"password":"secret"}`,
		},
		{
			name: "market",
			path: "/api/market",
			body: `{"email":"a@b.co","emailOption":"hide","title":"Desk","location":"Seoul","category":"Furniture","price":"50000","description":"` + desc + `","pinned":true,"password":"secret"}`,
		},
		{
			name: "service",
			path: "/api/services",
			body: `{"email":"a@b.co","company":"Clinic","category":"Dental","location":"Seoul","kakaoTalk":"clinic1","message":"` + desc + `","pinned":true,"password":"secret"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStore{}
			a := mustNewApp(t, Config{
				Store:       st,
				BotCheck:    botcheck.Mock{Password: "secret"},
				PinsEnabled: false,
			})
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			a.NewRouter().ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403, body = %q", rec.Code, rec.Body.String())
			}
			if st.job != nil || st.market != nil || st.service != nil {
				t.Fatal("listing should not be saved when pins are disabled")
			}
		})
	}

	t.Run("unpinned post still allowed", func(t *testing.T) {
		st := &fakeStore{}
		a := mustNewApp(t, Config{
			Store:       st,
			BotCheck:    botcheck.Mock{Password: "secret"},
			PinsEnabled: false,
		})
		body := `{"email":"a@b.co","emailOption":"hide","title":"Desk","location":"Seoul","category":"Furniture","price":"50000","description":"` + desc + `","pinned":false,"password":"secret"}`
		req := httptest.NewRequest(http.MethodPost, "/api/market", strings.NewReader(body))
		rec := httptest.NewRecorder()
		a.NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201, body = %q", rec.Code, rec.Body.String())
		}
	})
}

func TestPostingDisabledReturnsServiceUnavailable(t *testing.T) {
	a := mustNewApp(t, Config{
		Store:         &fakeStore{},
		Payments:      payment.Mock{},
		PinsEnabled:   true,
		PostingPaused: true,
	})
	router := a.NewRouter()

	for _, path := range []string{
		"/api/jobs",
		"/api/market",
		"/api/services",
		"/api/listings/publish",
		"/api/payments/checkout",
	} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503, body = %q", rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("browsing stays up", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})
}

func TestNew(t *testing.T) {
	t.Run("requires store", func(t *testing.T) {
		if _, err := New(Config{}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want %v", err, ErrInvalidConfig)
		}
	})

	t.Run("requires payments when pins enabled", func(t *testing.T) {
		if _, err := New(Config{Store: &fakeStore{}, PinsEnabled: true}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want %v", err, ErrInvalidConfig)
		}
	})

	t.Run("applies defaults and clones CORS origins", func(t *testing.T) {
		origins := []string{"https://a.example"}
		a, err := New(Config{Store: &fakeStore{}, CORSOrigins: origins})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, ok := a.mail.(mail.Nop); !ok {
			t.Fatalf("mail = %T, want mail.Nop", a.mail)
		}
		if _, ok := a.botCheck.(botcheck.Mock); !ok {
			t.Fatalf("botCheck = %T, want botcheck.Mock", a.botCheck)
		}
		if a.log == nil || a.log.Handler() != slog.DiscardHandler {
			t.Fatalf("log handler = %T, want slog.DiscardHandler", a.log.Handler())
		}
		origins[0] = "https://mutated.example"
		if a.corsOrigins[0] != "https://a.example" {
			t.Fatalf("corsOrigins mutated to %v", a.corsOrigins)
		}
	})
}

func TestInjectedLoggerRecordsInternalErrors(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	a := mustNewApp(t, Config{
		Store:  &fakeStore{listingsErr: errors.New("ddb timeout")},
		Logger: logger,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	logged := buf.String()
	if !strings.Contains(logged, `"level":"ERROR"`) || !strings.Contains(logged, "listListings") || !strings.Contains(logged, "ddb timeout") {
		t.Fatalf("expected structured error log, got: %s", logged)
	}
	if strings.Contains(logged, `"level":"INFO"`) {
		t.Fatalf("unexpected INFO request log: %s", logged)
	}
}

func TestRecoverMiddlewareLogsPanicAndReturns500(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	a := mustNewApp(t, Config{
		Store:  &fakeStore{},
		Logger: logger,
	})

	h := a.recoverMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("kaboom")
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	logged := buf.String()
	if !strings.Contains(logged, `"level":"ERROR"`) || !strings.Contains(logged, "kaboom") {
		t.Fatalf("expected panic error log, got: %s", logged)
	}
}

func TestRouterCORSAndMethodNotAllowed(t *testing.T) {
	a := mustNewApp(t, Config{
		Store:       &fakeStore{},
		CORSOrigins: []string{"https://pyeonhee.com"},
	})
	router := a.NewRouter()

	t.Run("CORS preflight", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/listings", nil)
		req.Header.Set("Origin", "https://pyeonhee.com")
		req.Header.Set("Access-Control-Request-Method", "POST")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://pyeonhee.com" {
			t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, "https://pyeonhee.com")
		}
	})

	t.Run("unsupported method returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/listings", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})
}

func TestListListingsAgainstDynamoDB(t *testing.T) {
	tableName := os.Getenv("TABLE_NAME")
	if tableName == "" {
		t.Skip("TABLE_NAME not set; skipping live DynamoDB check")
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(store.Config{DB: dynamodb.NewFromConfig(awsCfg), Table: tableName})
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(Config{Store: st})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	rec := httptest.NewRecorder()

	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
	}
	var resp ListingsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("expected JSON listings object, got %q: %v", rec.Body.String(), err)
	}
	if resp.Jobs == nil || resp.Market == nil || resp.Services == nil {
		t.Fatalf("expected non-nil listing slices, got %+v", resp)
	}
}
