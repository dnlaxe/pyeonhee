package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type contactRequest struct {
	Kind          store.EntityType `json:"kind"`
	ID            string           `json:"id"`
	Email         string           `json:"email"`
	Message       string           `json:"message"`
	BotCheckToken string           `json:"botCheckToken"`
}

func (a *App) contact(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)

	var req contactRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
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
		posterEmail string
		title       string
		linkPath    string
		status      store.Status
		emailOption store.EmailOption
		expiresAt   int64
		err         error
	)

	switch req.Kind {
	case store.EntityWork:
		item, e := a.store.GetWork(r.Context(), req.ID)
		err = e
		posterEmail, title, status, emailOption, expiresAt = item.PosterEmail, item.Title, item.Status, item.EmailOption, item.ExpiresAt
		linkPath = "/work/" + item.ID
	case store.EntityForSale:
		item, e := a.store.GetForSale(r.Context(), req.ID)
		err = e
		posterEmail, title, status, emailOption, expiresAt = item.PosterEmail, item.Title, item.Status, item.EmailOption, item.ExpiresAt
		linkPath = "/for-sale/" + item.ID
	default:
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, "contact: get", err)
		return
	}
	if status != store.StatusPublished || isListingExpired(expiresAt, time.Now()) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if emailOption != store.EmailOptionHide {
		http.Error(w, "contact not available", http.StatusConflict)
		return
	}
	if a.mailRelayDomain == "" {
		a.writeInternalError(r.Context(), w, "contact: relay", errors.New("MAIL_RELAY_DOMAIN not set"))
		return
	}

	base := strings.TrimRight(a.siteURL, "/")
	link := base + linkPath

	now := time.Now().UTC()
	token := strings.ToLower(rand.Text())
	relayItem := store.RelayItem{
		PK:           store.RelayPK(token),
		SK:           store.SortKeyMeta,
		EntityType:   store.EntityRelay,
		Token:        token,
		ListingKind:  req.Kind,
		ListingID:    req.ID,
		ListingTitle: title,
		ListingURL:   link,
		SenderEmail:  req.Email,
		PosterEmail:  posterEmail,
		CreatedAt:    now.Format(time.RFC3339),
		TTL:          now.Add(store.RelayTTL).Unix(),
	}
	if err := a.store.PutRelay(r.Context(), relayItem); err != nil {
		a.writeInternalError(r.Context(), w, "contact: put relay", err)
		return
	}

	relayAddr := mail.RelayAddress(token, a.mailRelayDomain)
	if err := a.mail.SendContact(r.Context(), posterEmail, relayAddr, title, link, req.Message); err != nil {
		a.writeInternalError(r.Context(), w, "contact: send", err)
		return
	}

	a.writeJSON(r.Context(), w, http.StatusOK, map[string]string{"status": "sent"})
}
