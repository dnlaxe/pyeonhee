package app

import (
	"cmp"
	"encoding/xml"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

const (
	sitemapNamespace   = "http://www.sitemaps.org/schemas/sitemap/0.9"
	defaultSiteURL     = "https://pyeonhee.com"
	sitemapCacheHeader = "public, max-age=900"
)

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

func sortSitemapEntries(entries []sitemapURL) {
	slices.SortFunc(entries, func(a, b sitemapURL) int {
		return cmp.Or(
			cmp.Compare(b.LastMod, a.LastMod),
			cmp.Compare(a.Loc, b.Loc),
		)
	})
}

func buildSitemap(siteURL string, published store.PublishedListings, now time.Time) sitemapURLSet {
	base := cmp.Or(strings.TrimRight(strings.TrimSpace(siteURL), "/"), defaultSiteURL)

	urls := make([]sitemapURL, 0, 5+len(published.Work)+len(published.ForSale)+len(published.Services))
	for _, path := range []string{"/", "/work", "/for-sale", "/services", "/faq"} {
		urls = append(urls, sitemapURL{Loc: base + path})
	}

	workURLs := make([]sitemapURL, 0, len(published.Work))
	for _, item := range published.Work {
		if isListingExpired(item.ExpiresAt, now) {
			continue
		}
		workURLs = append(workURLs, sitemapURL{
			Loc:     base + "/work/" + url.PathEscape(item.ID),
			LastMod: item.CreatedAt,
		})
	}
	sortSitemapEntries(workURLs)
	urls = append(urls, workURLs...)

	forSaleURLs := make([]sitemapURL, 0, len(published.ForSale))
	for _, item := range published.ForSale {
		if isListingExpired(item.ExpiresAt, now) {
			continue
		}
		forSaleURLs = append(forSaleURLs, sitemapURL{
			Loc:     base + "/for-sale/" + url.PathEscape(item.ID),
			LastMod: item.CreatedAt,
		})
	}
	sortSitemapEntries(forSaleURLs)
	urls = append(urls, forSaleURLs...)

	serviceURLs := make([]sitemapURL, 0, len(published.Services))
	for _, item := range published.Services {
		if isListingExpired(item.ExpiresAt, now) {
			continue
		}
		serviceURLs = append(serviceURLs, sitemapURL{
			Loc:     base + "/services/" + url.PathEscape(item.ID),
			LastMod: item.CreatedAt,
		})
	}
	sortSitemapEntries(serviceURLs)
	urls = append(urls, serviceURLs...)

	return sitemapURLSet{
		Xmlns: sitemapNamespace,
		URLs:  urls,
	}
}

func (a *App) sitemap(w http.ResponseWriter, r *http.Request) {
	published, err := a.store.ListPublishedListings(r.Context())
	if err != nil {
		a.writeInternalError(r.Context(), w, "sitemap", err)
		return
	}

	body, err := xml.MarshalIndent(buildSitemap(a.siteURL, published, time.Now()), "", "  ")
	if err != nil {
		a.writeInternalError(r.Context(), w, "sitemap marshal", err)
		return
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", sitemapCacheHeader)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(append([]byte(xml.Header), body...)); err != nil {
		a.log.ErrorContext(r.Context(), "write sitemap failed", "err", err)
	}
}
