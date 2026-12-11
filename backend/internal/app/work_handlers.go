package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func (a *App) getWork(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}

	item, err := a.store.GetWork(r.Context(), id)
	now := time.Now()
	if errors.Is(err, store.ErrNotFound) || (err == nil && (item.Status != store.StatusPublished || isListingExpired(item.ExpiresAt, now))) {
		http.Error(w, "work not found", http.StatusNotFound)
		return
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, "getWork", err)
		return
	}

	work := toWorkResponse(item, now)
	work.Logo = a.mediaURL(work.Logo)
	a.writeJSON(r.Context(), w, http.StatusOK, work)
}

func (a *App) createWork(w http.ResponseWriter, r *http.Request) {
	if a.postingPaused {
		http.Error(w, "posting is temporarily paused", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxListingBodyBytes)

	var req CreateWorkRequest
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

	var specs []photo.Spec
	if req.Logo != nil {
		specs = []photo.Spec{*req.Logo}
	}
	keys, uploads, err := a.presignPhotos(r.Context(), specs)
	if err != nil {
		a.writeInternalError(r.Context(), w, "createWork", err)
		return
	}
	var logo string
	if len(keys) == 1 {
		logo = keys[0]
	}

	id := rand.Text()
	if err := a.store.PutWork(r.Context(), req.toWorkItem(id, logo, time.Now())); err != nil {
		a.writeInternalError(r.Context(), w, "createWork", err)
		return
	}

	a.writeJSON(r.Context(), w, http.StatusCreated, createListingResponse{ID: id, Uploads: uploads})
}
