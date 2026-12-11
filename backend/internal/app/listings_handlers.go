package app

import (
	"cmp"
	"net/http"
	"slices"
	"time"
)

type ListingsResponse struct {
	Work     []WorkResponse    `json:"work"`
	ForSale  []ForSaleResponse `json:"forSale"`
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

	work := make([]WorkResponse, 0, len(published.Work))
	for _, item := range published.Work {
		if isListingExpired(item.ExpiresAt, now) {
			continue
		}
		w := toWorkResponse(item, now)
		w.Logo = a.mediaURL(w.Logo)
		work = append(work, w)
	}
	slices.SortStableFunc(work, func(a, b WorkResponse) int {
		return comparePinnedCreatedDesc(a.Pinned, a.CreatedAt, b.Pinned, b.CreatedAt)
	})

	forSale := make([]ForSaleResponse, 0, len(published.ForSale))
	for _, item := range published.ForSale {
		if isListingExpired(item.ExpiresAt, now) {
			continue
		}
		m := toForSaleResponse(item, now)
		m.Images = a.mediaURLs(m.Images)
		forSale = append(forSale, m)
	}
	slices.SortStableFunc(forSale, func(a, b ForSaleResponse) int {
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
		Work:     work,
		ForSale:  forSale,
		Services: services,
	})
}
