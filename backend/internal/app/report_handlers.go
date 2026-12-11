package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dnlaxe/pyeonhee/backend/internal/notify"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type reportRequest struct {
	Kind          store.EntityType `json:"kind"`
	ID            string           `json:"id"`
	Email         string           `json:"email"`
	Message       string           `json:"message"`
	BotCheckToken string           `json:"botCheckToken"`
}

func (a *App) report(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxListingBodyBytes)

	var req reportRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeDecodeError(w, err)
		return
	}

	if err := a.botCheck.Verify(r.Context(), req.BotCheckToken); err != nil {
		a.writeBotCheckError(r.Context(), w, err)
		return
	}

	req.Email = strings.TrimSpace(req.Email)
	req.Message = strings.TrimSpace(req.Message)
	errs := map[string]string{}
	if req.Email == "" {
		errs["email"] = "Enter an email address."
	} else if utf8.RuneCountInString(req.Email) > maxEmailLength {
		errs["email"] = "Shorten the email address."
	} else if !emailPattern.MatchString(req.Email) {
		errs["email"] = "Enter a full email address, like name@example.com."
	}
	msgLen := utf8.RuneCountInString(req.Message)
	switch {
	case msgLen == 0:
		errs["message"] = "Enter a message."
	case msgLen < minShortMessageLength:
		errs["message"] = "Make the message a little longer."
	case msgLen > maxShortMessageLength:
		errs["message"] = "Shorten the message."
	}
	if req.ID == "" {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	if len(errs) > 0 {
		a.writeValidationErrors(r.Context(), w, errs)
		return
	}

	var (
		title     string
		linkPath  string
		status    store.Status
		expiresAt int64
		err       error
	)

	switch req.Kind {
	case store.EntityWork:
		item, e := a.store.GetWork(r.Context(), req.ID)
		err = e
		title, status, expiresAt = item.Title, item.Status, item.ExpiresAt
		linkPath = "/work/" + item.ID
	case store.EntityForSale:
		item, e := a.store.GetForSale(r.Context(), req.ID)
		err = e
		title, status, expiresAt = item.Title, item.Status, item.ExpiresAt
		linkPath = "/for-sale/" + item.ID
	case store.EntityService:
		item, e := a.store.GetService(r.Context(), req.ID)
		err = e
		title, status, expiresAt = item.Company, item.Status, item.ExpiresAt
		linkPath = "/services/" + item.ID
	default:
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, "report: get", err)
		return
	}
	if status != store.StatusPublished || isListingExpired(expiresAt, time.Now()) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	id := rand.Text()
	now := time.Now().UTC().Format(time.RFC3339)
	item := store.ReportItem{
		PK:            store.ReportPartitionKey,
		SK:            store.ReportSK(now, id),
		EntityType:    store.EntityReport,
		ID:            id,
		ListingKind:   req.Kind,
		ListingID:     req.ID,
		ListingTitle:  title,
		ReporterEmail: req.Email,
		Message:       req.Message,
		Status:        store.ReportStatusOpen,
		CreatedAt:     now,
	}

	if err := a.store.PutReport(r.Context(), item); err != nil {
		a.writeInternalError(r.Context(), w, "report: put", err)
		return
	}

	listingURL := strings.TrimRight(a.siteURL, "/") + linkPath
	if err := a.notifier.NotifyReport(r.Context(), notify.ReportAlert{
		ReportID:      id,
		ListingKind:   string(req.Kind),
		ListingID:     req.ID,
		ListingTitle:  title,
		ListingURL:    listingURL,
		ReporterEmail: req.Email,
		Message:       req.Message,
	}); err != nil {
		a.log.ErrorContext(r.Context(), "notify report failed", "report_id", id, "kind", req.Kind, "listing_id", req.ID, "err", err)
	}

	a.writeJSON(r.Context(), w, http.StatusCreated, map[string]string{"id": id, "status": "received"})
}
