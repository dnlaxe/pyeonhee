package app

import (
	"cmp"
	"net/http"
	"slices"
	"time"
)

// ListingsResponse is the JSON payload returned by GET /api/listings.
type ListingsResponse struct {
	Jobs     []JobResponse     `json:"jobs"`
	Market   []MarketResponse  `json:"market"`
	Services []ServiceResponse `json:"services"`
}

func isListingExpired(expiresAt int64, now time.Time) bool {
	return expiresAt > 0 && now.Unix() >= expiresAt
}

func isListingPinned(pinned bool, pinnedUntil int64, now time.Time) bool {
	if !pinned {
		return false
	}
	if pinnedUntil > 0 {
		return now.Unix() < pinnedUntil
	}
	return true
}

func comparePinnedCreatedDesc(pinnedA bool, createdAtA string, pinnedB bool, createdAtB string) int {
	if pinnedA != pinnedB {
		if pinnedA {
			return -1
		}
		return 1
	}
	return cmp.Compare(createdAtB, createdAtA)
}

func (a *App) listListings(w http.ResponseWriter, r *http.Request) {
	published, err := a.store.ListPublishedListings(r.Context())
	if err != nil {
		a.writeInternalError(r.Context(), w, "listListings", err)
		return
	}
	now := time.Now()

	jobs := make([]JobResponse, 0, len(published.Jobs))
	for _, item := range published.Jobs {
		if isListingExpired(item.ExpiresAt, now) {
			continue
		}
		job := toJobResponse(item, now)
		job.Logo = a.mediaURL(job.Logo)
		jobs = append(jobs, job)
	}
	slices.SortStableFunc(jobs, func(a, b JobResponse) int {
		return comparePinnedCreatedDesc(a.Pinned, a.CreatedAt, b.Pinned, b.CreatedAt)
	})

	market := make([]MarketResponse, 0, len(published.Market))
	for _, item := range published.Market {
		if isListingExpired(item.ExpiresAt, now) {
			continue
		}
		m := toMarketResponse(item, now)
		m.Images = a.mediaURLs(m.Images)
		market = append(market, m)
	}
	slices.SortStableFunc(market, func(a, b MarketResponse) int {
		return comparePinnedCreatedDesc(a.Pinned, a.CreatedAt, b.Pinned, b.CreatedAt)
	})

	services := make([]ServiceResponse, 0, len(published.Services))
	for _, item := range published.Services {
		if isListingExpired(item.ExpiresAt, now) {
			continue
		}
		svc := toServiceResponse(item, now)
		svc.Logo = a.mediaURL(svc.Logo)
		services = append(services, svc)
	}
	slices.SortStableFunc(services, func(a, b ServiceResponse) int {
		return comparePinnedCreatedDesc(a.Pinned, a.CreatedAt, b.Pinned, b.CreatedAt)
	})

	a.writeJSON(r.Context(), w, http.StatusOK, ListingsResponse{
		Jobs:     jobs,
		Market:   market,
		Services: services,
	})
}
