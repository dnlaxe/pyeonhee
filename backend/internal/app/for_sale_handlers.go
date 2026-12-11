package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func (a *App) getForSale(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}

	item, err := a.store.GetForSale(r.Context(), id)
	now := time.Now()
	if errors.Is(err, store.ErrNotFound) || (err == nil && (item.Status != store.StatusPublished || isListingExpired(item.ExpiresAt, now))) {
		http.Error(w, "for-sale listing not found", http.StatusNotFound)
		return
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, "getForSale", err)
		return
	}

	forSale := toForSaleResponse(item, now)
	forSale.Images = a.mediaURLs(forSale.Images)
	a.writeJSON(r.Context(), w, http.StatusOK, forSale)
}

func (a *App) createForSale(w http.ResponseWriter, r *http.Request) {
	if a.postingPaused {
		http.Error(w, "posting is temporarily paused", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxListingBodyBytes)

	var req CreateForSaleRequest
	data := json.NewDecoder(r.Body)
	data.DisallowUnknownFields()
	if err := data.Decode(&req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if req.Pinned && !a.pinsEnabled {
		http.Error(w, "pinning is currently disabled", http.StatusForbidden)
		return
	}

	if err := a.botCheck.Verify(r.Context(), req.BotCheckToken); err != nil {
		a.writeBotCheckError(r.Context(), w, err)
		return
	}

	req.normalize()
	if errs := req.validate(); len(errs) > 0 {
		a.writeValidationErrors(r.Context(), w, errs)
		return
	}

	keys, uploads, err := a.presignPhotos(r.Context(), req.Images)
	if err != nil {
		a.writeInternalError(r.Context(), w, "createForSale", err)
		return
	}

	id := rand.Text()
	if err := a.store.PutForSale(r.Context(), req.toForSaleItem(id, keys, time.Now())); err != nil {
		a.writeInternalError(r.Context(), w, "createForSale", err)
		return
	}

	a.writeJSON(r.Context(), w, http.StatusCreated, createListingResponse{ID: id, Uploads: uploads})
}
