package app

import (
	"net/http"
	"sort"
	"time"
)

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

func (a *App) listListings(w http.ResponseWriter, r *http.Request) {
	published, err := a.Store.ListPublishedListings(r.Context())
	if err != nil {
		writeInternalError(w, "listListings", err)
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
	sort.SliceStable(jobs, func(i, j int) bool {
		if jobs[i].Pinned != jobs[j].Pinned {
			return jobs[i].Pinned
		}
		return jobs[i].CreatedAt > jobs[j].CreatedAt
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
	sort.SliceStable(market, func(i, j int) bool {
		if market[i].Pinned != market[j].Pinned {
			return market[i].Pinned
		}
		return market[i].CreatedAt > market[j].CreatedAt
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
	sort.SliceStable(services, func(i, j int) bool {
		if services[i].Pinned != services[j].Pinned {
			return services[i].Pinned
		}
		return services[i].CreatedAt > services[j].CreatedAt
	})

	writeJSON(w, http.StatusOK, ListingsResponse{
		Jobs:     jobs,
		Market:   market,
		Services: services,
	})
}
