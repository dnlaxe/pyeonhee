package app

import (
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func TestSitemapHandler(t *testing.T) {
	t.Parallel()

	now := time.Now()
	future := now.Add(24 * time.Hour).Unix()
	past := now.Add(-24 * time.Hour).Unix()

	fs := &fakeStore{
		listings: store.PublishedListings{
			Work: []store.WorkItem{
				{ID: "w-active", CreatedAt: "2026-12-20T01:00:00Z", ExpiresAt: future},
				{ID: "w-expired", CreatedAt: "2026-11-01T01:00:00Z", ExpiresAt: past},
			},
			ForSale: []store.ForSaleItem{
				{ID: "fs-active", CreatedAt: "2026-12-21T02:00:00Z", ExpiresAt: future},
				{ID: "fs-expired", CreatedAt: "2026-11-02T02:00:00Z", ExpiresAt: past},
			},
			Services: []store.ServiceItem{
				{ID: "svc-active", CreatedAt: "2026-12-22T03:00:00Z", ExpiresAt: future},
				{ID: "svc-expired", CreatedAt: "2026-11-03T03:00:00Z", ExpiresAt: past},
			},
		},
	}

	a, err := New(Config{
		Store:   fs,
		SiteURL: "https://pyeonhee.com",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/sitemap.xml", nil)
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/xml; charset=utf-8" {
		t.Errorf("Content-Type = %q, want %q", got, "application/xml; charset=utf-8")
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=900" {
		t.Errorf("Cache-Control = %q, want %q", got, "public, max-age=900")
	}
	if !strings.HasPrefix(rec.Body.String(), xml.Header) {
		t.Errorf("expected XML header prefix, got:\n%s", rec.Body.String())
	}

	var parsed sitemapURLSet
	if err := xml.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("xml.Unmarshal: %v\nbody:\n%s", err, rec.Body.String())
	}
	if parsed.Xmlns != sitemapNamespace {
		t.Errorf("xmlns = %q, want %q", parsed.Xmlns, sitemapNamespace)
	}

	want := []sitemapURL{
		{Loc: "https://pyeonhee.com/"},
		{Loc: "https://pyeonhee.com/work"},
		{Loc: "https://pyeonhee.com/for-sale"},
		{Loc: "https://pyeonhee.com/services"},
		{Loc: "https://pyeonhee.com/faq"},
		{Loc: "https://pyeonhee.com/work/w-active", LastMod: "2026-12-20T01:00:00Z"},
		{Loc: "https://pyeonhee.com/for-sale/fs-active", LastMod: "2026-12-21T02:00:00Z"},
		{Loc: "https://pyeonhee.com/services/svc-active", LastMod: "2026-12-22T03:00:00Z"},
	}
	if !slices.Equal(parsed.URLs, want) {
		t.Errorf("URLs mismatch:\ngot:  %+v\nwant: %+v", parsed.URLs, want)
	}
}

func TestBuildSitemapNormalizationAndSorting(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	future := now.Add(24 * time.Hour).Unix()

	t.Run("strips trailing slash and falls back to default site URL", func(t *testing.T) {
		t.Parallel()
		for _, input := range []string{"https://pyeonhee.com/", "", "   "} {
			sm := buildSitemap(input, store.PublishedListings{}, now)
			if len(sm.URLs) != 5 {
				t.Fatalf("input %q: got %d URLs, want 5", input, len(sm.URLs))
			}
			if sm.URLs[0].Loc != "https://pyeonhee.com/" {
				t.Errorf("input %q: root loc = %q, want %q", input, sm.URLs[0].Loc, "https://pyeonhee.com/")
			}
			if sm.URLs[4].Loc != "https://pyeonhee.com/faq" {
				t.Errorf("input %q: faq loc = %q, want %q", input, sm.URLs[4].Loc, "https://pyeonhee.com/faq")
			}
		}
	})

	t.Run("sorts listings newest-first with ID tie-breaker", func(t *testing.T) {
		t.Parallel()
		sm := buildSitemap("https://pyeonhee.com", store.PublishedListings{
			Work: []store.WorkItem{
				{ID: "w-old", CreatedAt: "2026-12-10T00:00:00Z", ExpiresAt: future},
				{ID: "w-b", CreatedAt: "2026-12-20T00:00:00Z", ExpiresAt: future},
				{ID: "w-a", CreatedAt: "2026-12-20T00:00:00Z", ExpiresAt: future},
			},
		}, now)

		got := sm.URLs[5:]
		want := []sitemapURL{
			{Loc: "https://pyeonhee.com/work/w-a", LastMod: "2026-12-20T00:00:00Z"},
			{Loc: "https://pyeonhee.com/work/w-b", LastMod: "2026-12-20T00:00:00Z"},
			{Loc: "https://pyeonhee.com/work/w-old", LastMod: "2026-12-10T00:00:00Z"},
		}
		if !slices.Equal(got, want) {
			t.Errorf("listing order mismatch:\ngot:  %+v\nwant: %+v", got, want)
		}
	})
}

func TestSitemapHandlerStoreError(t *testing.T) {
	t.Parallel()

	fs := &fakeStore{listingsErr: errors.New("ddb down")}
	a, err := New(Config{Store: fs, SiteURL: "https://pyeonhee.com"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/sitemap.xml", nil)
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", rec.Code)
	}
}
