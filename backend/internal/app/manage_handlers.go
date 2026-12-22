package app

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

const statusExpired store.Status = "expired"

type manageRequest struct {
	Kind  store.EntityType `json:"kind"`
	ID    string           `json:"id"`
	Token string           `json:"token"`
}

type manageListingResponse struct {
	Kind      store.EntityType `json:"kind"`
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Status    store.Status     `json:"status"`
	Pinned    bool             `json:"pinned"`
	CreatedAt string           `json:"createdAt"`
}

type manageListing struct {
	id              string
	title           string
	status          store.Status
	pinned          bool
	pinnedUntil     int64
	createdAt       string
	expiresAt       int64
	manageTokenHash string
	photos          []string
}

func (a *App) manageListing(w http.ResponseWriter, r *http.Request) {
	req, _, ok := decodeManageRequest(w, r)
	if !ok {
		return
	}

	listing, ok := a.loadAuthorizedManageListing(w, r, "manage", req)
	if !ok {
		return
	}

	now := time.Now()
	status := listing.status
	if status == store.StatusPublished && isListingExpired(listing.expiresAt, now) {
		status = statusExpired
	}

	a.writeJSON(r.Context(), w, http.StatusOK, manageListingResponse{
		Kind:      req.Kind,
		ID:        listing.id,
		Title:     listing.title,
		Status:    status,
		Pinned:    status == store.StatusPublished && isListingPinned(listing.pinned, listing.pinnedUntil, now),
		CreatedAt: listing.createdAt,
	})
}

func (a *App) takedownListing(w http.ResponseWriter, r *http.Request) {
	req, pk, ok := decodeManageRequest(w, r)
	if !ok {
		return
	}

	listing, ok := a.loadAuthorizedManageListing(w, r, "takedown", req)
	if !ok {
		return
	}

	if listing.status == store.StatusRemoved {
		a.writeJSON(r.Context(), w, http.StatusOK, map[string]store.Status{"status": store.StatusRemoved})
		return
	}

	now := time.Now()
	if listing.status != store.StatusPublished || isListingExpired(listing.expiresAt, now) {
		http.Error(w, "listing is no longer live", http.StatusConflict)
		return
	}

	err := a.store.Remove(
		r.Context(),
		pk,
		hashManageToken(req.Token),
		now.UTC().Format(time.RFC3339),
		now.Add(store.RemovedTTL).Unix(),
	)
	if err != nil {
		if errors.Is(err, store.ErrNotPublished) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		a.writeInternalError(r.Context(), w, "takedown: remove", err)
		return
	}

	a.deleteListingPhotos(r.Context(), req.Kind, listing.id, listing.photos)
	a.writeJSON(r.Context(), w, http.StatusOK, map[string]store.Status{"status": store.StatusRemoved})
}

func (a *App) deleteListingPhotos(ctx context.Context, kind store.EntityType, id string, photos []string) {
	if len(photos) == 0 || a.photos == nil {
		return
	}
	for _, key := range photos {
		if err := a.photos.Delete(ctx, key); err != nil {
			a.log.ErrorContext(ctx, "takedown: delete photo failed", "kind", kind, "listing_id", id, "key", key, "err", err)
		}
	}
}

func decodeManageRequest(w http.ResponseWriter, r *http.Request) (manageRequest, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)

	var req manageRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.ID == "" || req.Token == "" {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return manageRequest{}, "", false
	}
	pk, ok := listingPK(req.Kind, req.ID)
	if !ok {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return manageRequest{}, "", false
	}
	return req, pk, true
}

func (a *App) loadAuthorizedManageListing(w http.ResponseWriter, r *http.Request, op string, req manageRequest) (manageListing, bool) {
	listing, err := a.getManageListing(r.Context(), req.Kind, req.ID)
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return manageListing{}, false
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, op+": get", err)
		return manageListing{}, false
	}
	if listing.status == store.StatusPending || !manageTokenMatches(listing.manageTokenHash, req.Token) {
		http.Error(w, "not found", http.StatusNotFound)
		return manageListing{}, false
	}
	return listing, true
}

func manageTokenMatches(storedHash, rawToken string) bool {
	if storedHash == "" || rawToken == "" {
		return false
	}
	gotHash := hashManageToken(rawToken)
	return subtle.ConstantTimeCompare([]byte(storedHash), []byte(gotHash)) == 1
}

func (a *App) getManageListing(ctx context.Context, kind store.EntityType, id string) (manageListing, error) {
	switch kind {
	case store.EntityWork:
		item, err := a.store.GetWork(ctx, id)
		if err != nil {
			return manageListing{}, err
		}
		var photos []string
		if item.Logo != "" {
			photos = []string{item.Logo}
		}
		return manageListing{
			id:              item.ID,
			title:           item.Title,
			status:          item.Status,
			pinned:          item.Pinned,
			pinnedUntil:     item.PinnedUntil,
			createdAt:       item.CreatedAt,
			expiresAt:       item.ExpiresAt,
			manageTokenHash: item.ManageTokenHash,
			photos:          photos,
		}, nil
	case store.EntityForSale:
		item, err := a.store.GetForSale(ctx, id)
		if err != nil {
			return manageListing{}, err
		}
		return manageListing{
			id:              item.ID,
			title:           item.Title,
			status:          item.Status,
			pinned:          item.Pinned,
			pinnedUntil:     item.PinnedUntil,
			createdAt:       item.CreatedAt,
			expiresAt:       item.ExpiresAt,
			manageTokenHash: item.ManageTokenHash,
			photos:          item.Images,
		}, nil
	case store.EntityService:
		item, err := a.store.GetService(ctx, id)
		if err != nil {
			return manageListing{}, err
		}
		var photos []string
		if item.Logo != "" {
			photos = []string{item.Logo}
		}
		return manageListing{
			id:              item.ID,
			title:           item.Company,
			status:          item.Status,
			pinned:          item.Pinned,
			pinnedUntil:     item.PinnedUntil,
			createdAt:       item.CreatedAt,
			expiresAt:       item.ExpiresAt,
			manageTokenHash: item.ManageTokenHash,
			photos:          photos,
		}, nil
	default:
		return manageListing{}, store.ErrNotFound
	}
}
