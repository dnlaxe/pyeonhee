package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

const (
	jobPriceKRW      = 5000
	jobOrderName     = "pyeonhee job post"
	marketPriceKRW   = 5000
	marketOrderName  = "pyeonhee market post"
	servicePriceKRW  = 5000
	serviceOrderName = "pyeonhee service post"
)

type checkoutRequest struct {
	Kind store.EntityType `json:"kind"`
	ID   string           `json:"id"`
}

type checkoutResponse struct {
	OrderID   string `json:"orderId"`
	Amount    int64  `json:"amount"`
	OrderName string `json:"orderName"`
}

type confirmRequest struct {
	Kind       store.EntityType `json:"kind"`
	ID         string           `json:"id"`
	OrderID    string           `json:"orderId"`
	PaymentKey string           `json:"paymentKey"`
	Amount     int64            `json:"amount"`
}

type payListing struct {
	id      string
	status  store.Status
	pinned  bool
	orderID string
	amount  int64
	email   string
	title   string
	photos  []string
	ttl     int64
}

func (a *App) checkout(w http.ResponseWriter, r *http.Request) {
	if a.postingPaused {
		http.Error(w, "posting is temporarily paused", http.StatusServiceUnavailable)
		return
	}
	if !a.pinsEnabled {
		http.Error(w, "payments are currently disabled", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)

	var req checkoutRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.ID == "" {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	kind := req.Kind
	id := req.ID

	var amount int64
	var orderName string
	var pk string
	switch kind {
	case store.EntityJob:
		amount, orderName, pk = jobPriceKRW, jobOrderName, store.JobPK(id)
	case store.EntityMarket:
		amount, orderName, pk = marketPriceKRW, marketOrderName, store.MarketPK(id)
	case store.EntityService:
		amount, orderName, pk = servicePriceKRW, serviceOrderName, store.ServicePK(id)
	default:
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	listing, err := a.getPayListing(r.Context(), kind, id)
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, "checkout: get", err)
		return
	}
	if listing.status != store.StatusPending {
		http.Error(w, store.ErrNotPending.Error(), http.StatusConflict)
		return
	}
	if !listing.pinned {
		http.Error(w, "listing does not require payment", http.StatusBadRequest)
		return
	}
	if listing.ttl > 0 && time.Now().Unix() > listing.ttl {
		http.Error(w, "listing draft expired", http.StatusGone)
		return
	}
	if !a.checkListingPhotos(r.Context(), w, "checkout", listing.photos) {
		return
	}

	orderID := rand.Text()
	err = a.store.SetOrder(r.Context(), pk, listing.orderID, orderID, amount)
	if err != nil {
		if errors.Is(err, store.ErrNotPending) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		a.writeInternalError(r.Context(), w, "checkout", err)
		return
	}

	a.writeJSON(r.Context(), w, http.StatusOK, checkoutResponse{
		OrderID:   orderID,
		Amount:    amount,
		OrderName: orderName,
	})
}

func (a *App) getPayListing(ctx context.Context, kind store.EntityType, id string) (payListing, error) {
	switch kind {
	case store.EntityJob:
		item, err := a.store.GetJob(ctx, id)
		if err != nil {
			return payListing{}, err
		}
		var photos []string
		if item.Logo != "" {
			photos = []string{item.Logo}
		}
		return payListing{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: item.PosterEmail, title: item.Title, photos: photos, ttl: item.TTL}, nil
	case store.EntityMarket:
		item, err := a.store.GetMarket(ctx, id)
		if err != nil {
			return payListing{}, err
		}
		return payListing{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: item.PosterEmail, title: item.Title, photos: item.Images, ttl: item.TTL}, nil
	case store.EntityService:
		item, err := a.store.GetService(ctx, id)
		if err != nil {
			return payListing{}, err
		}
		var photos []string
		if item.Logo != "" {
			photos = []string{item.Logo}
		}
		email := cmp.Or(item.PosterEmail, item.Contact)
		return payListing{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: email, title: item.Company, photos: photos, ttl: item.TTL}, nil
	default:
		return payListing{}, store.ErrNotFound
	}
}

func (a *App) confirmPayment(w http.ResponseWriter, r *http.Request) {
	if !a.pinsEnabled {
		http.Error(w, "payments are currently disabled", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)

	var req confirmRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.OrderID == "" || req.PaymentKey == "" || req.ID == "" {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	kind := req.Kind
	switch kind {
	case store.EntityJob, store.EntityMarket, store.EntityService:
	default:
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	id := req.ID

	listing, err := a.getPayListing(r.Context(), kind, id)
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, "confirm: get", err)
		return
	}

	if listing.status == store.StatusPublished && listing.orderID == req.OrderID {
		a.writePaymentConfirmed(r.Context(), w)
		return
	}
	if listing.status != store.StatusPending {
		http.Error(w, store.ErrNotPending.Error(), http.StatusConflict)
		return
	}
	if listing.orderID == "" || listing.orderID != req.OrderID || listing.amount != req.Amount {
		http.Error(w, "order does not match", http.StatusBadRequest)
		return
	}

	err = a.payments.Confirm(r.Context(), payment.ConfirmRequest{
		PaymentKey: req.PaymentKey,
		OrderID:    listing.orderID,
		Amount:     listing.amount,
	})

	if errors.Is(err, payment.ErrDeclined) {
		http.Error(w, "payment declined", http.StatusPaymentRequired)
		return
	}
	if err != nil && !errors.Is(err, payment.ErrAlreadyConfirmed) {
		a.writeInternalError(r.Context(), w, "confirm: provider", err)
		return
	}

	if !a.promoteListingPhotos(r.Context(), w, "confirm", listing.photos) {
		return
	}

	manageToken := rand.Text()
	pk, _ := listingPK(kind, listing.id)
	err = a.store.Publish(r.Context(), pk, listing.orderID, req.PaymentKey, publishParams(kind, time.Now(), true, hashManageToken(manageToken)))
	if err != nil {
		if errors.Is(err, store.ErrNotPending) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		a.writeInternalError(r.Context(), w, "confirm: publish", err)
		return
	}

	a.sendPublishedEmail(r.Context(), kind, listing, manageToken)

	a.writePaymentConfirmed(r.Context(), w)
}

func (a *App) publishListing(w http.ResponseWriter, r *http.Request) {
	if a.postingPaused {
		http.Error(w, "posting is temporarily paused", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)

	var req checkoutRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.ID == "" {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	pk, ok := listingPK(req.Kind, req.ID)
	if !ok {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	listing, err := a.getPayListing(r.Context(), req.Kind, req.ID)
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, "publish: get", err)
		return
	}
	if listing.pinned {
		http.Error(w, "payment required for pinned listing", http.StatusPaymentRequired)
		return
	}
	if listing.status == store.StatusPublished {
		a.writePaymentConfirmed(r.Context(), w)
		return
	}
	if listing.status != store.StatusPending {
		http.Error(w, store.ErrNotPending.Error(), http.StatusConflict)
		return
	}
	if listing.ttl > 0 && time.Now().Unix() > listing.ttl {
		http.Error(w, "listing draft expired", http.StatusGone)
		return
	}
	if !a.checkListingPhotos(r.Context(), w, "publish", listing.photos) {
		return
	}
	if !a.promoteListingPhotos(r.Context(), w, "publish", listing.photos) {
		return
	}

	manageToken := rand.Text()
	if err := a.store.PublishFree(r.Context(), pk, publishParams(req.Kind, time.Now(), false, hashManageToken(manageToken))); err != nil {
		if errors.Is(err, store.ErrNotPending) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		a.writeInternalError(r.Context(), w, "publish: free", err)
		return
	}

	a.sendPublishedEmail(r.Context(), req.Kind, listing, manageToken)
	a.writePaymentConfirmed(r.Context(), w)
}

func hashManageToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func publishParams(kind store.EntityType, now time.Time, pinned bool, manageTokenHash string) store.PublishParams {
	var dur time.Duration
	switch kind {
	case store.EntityJob:
		dur = store.JobListingDuration
	case store.EntityMarket:
		dur = store.MarketListingDuration
	case store.EntityService:
		dur = store.ServiceListingDuration
	}
	expiresAt := now.Add(dur).Unix()
	p := store.PublishParams{
		ExpiresAt:       expiresAt,
		TTL:             expiresAt,
		ManageTokenHash: manageTokenHash,
	}
	if pinned {
		p.PinnedUntil = expiresAt
	}
	return p
}

func listingPK(kind store.EntityType, id string) (string, bool) {
	switch kind {
	case store.EntityJob:
		return store.JobPK(id), true
	case store.EntityMarket:
		return store.MarketPK(id), true
	case store.EntityService:
		return store.ServicePK(id), true
	default:
		return "", false
	}
}

func (a *App) checkListingPhotos(ctx context.Context, w http.ResponseWriter, op string, photos []string) bool {
	if len(photos) == 0 {
		return true
	}
	if a.photos == nil {
		a.writeInternalError(ctx, w, op, errors.New("UPLOADS_BUCKET not set"))
		return false
	}
	for _, key := range photos {
		if err := a.photos.CheckUpload(ctx, key); err != nil {
			if errors.Is(err, photo.ErrBadPhoto) {
				http.Error(w, "photo upload missing", http.StatusUnprocessableEntity)
				return false
			}
			a.writeInternalError(ctx, w, op+": photo", err)
			return false
		}
	}
	return true
}

func (a *App) promoteListingPhotos(ctx context.Context, w http.ResponseWriter, op string, photos []string) bool {
	if len(photos) == 0 {
		return true
	}
	if a.photos == nil {
		a.writeInternalError(ctx, w, op, errors.New("UPLOADS_BUCKET not set"))
		return false
	}
	for _, key := range photos {
		if err := a.photos.Promote(ctx, key); err != nil {
			a.writeInternalError(ctx, w, op+": promote photo", err)
			return false
		}
	}
	return true
}

func (a *App) sendPublishedEmail(ctx context.Context, kind store.EntityType, listing payListing, manageToken string) {
	base := strings.TrimRight(a.mediaBaseURL, "/")
	var link string
	switch kind {
	case store.EntityJob:
		link = base + "/jobs/" + listing.id
	case store.EntityMarket:
		link = base + "/market/" + listing.id
	case store.EntityService:
		link = base + "/services/" + listing.id
	default:
		link = base
	}
	var manageLink string
	if manageToken != "" {
		manageLink = base + "/manage/" + string(kind) + "/" + listing.id + "?token=" + url.QueryEscape(manageToken)
	}
	if err := a.mail.SendPublished(ctx, listing.email, listing.title, link, manageLink); err != nil {
		a.log.ErrorContext(ctx, "send published email failed", "kind", kind, "listing_id", listing.id, "err", err)
	}
}

func (a *App) writePaymentConfirmed(ctx context.Context, w http.ResponseWriter) {
	a.writeJSON(ctx, w, http.StatusOK, map[string]store.Status{"status": store.StatusPublished})
}
