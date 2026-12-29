package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

const (
	workPinPriceKRW     = 5000
	workPinOrderName    = "pyeonhee pinned work post"
	forSalePinPriceKRW  = 5000
	forSalePinOrderName = "pyeonhee pinned for-sale post"
	servicePinPriceKRW  = 5000
	servicePinOrderName = "pyeonhee pinned service post"
)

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

	var req listingRef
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
	case store.EntityWork:
		amount, orderName, pk = workPinPriceKRW, workPinOrderName, store.WorkPK(id)
	case store.EntityForSale:
		amount, orderName, pk = forSalePinPriceKRW, forSalePinOrderName, store.ForSalePK(id)
	case store.EntityService:
		amount, orderName, pk = servicePinPriceKRW, servicePinOrderName, store.ServicePK(id)
	default:
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	listing, err := a.getListingForPublish(r.Context(), kind, id)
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
	images, ok := a.checkListingPhotos(r.Context(), w, "checkout", listing.photos)
	if !ok {
		return
	}
	if !a.checkListingSpam(r.Context(), w, kind, listing, images) {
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
	case store.EntityWork, store.EntityForSale, store.EntityService:
	default:
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	id := req.ID

	listing, err := a.getListingForPublish(r.Context(), kind, id)
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		a.writeInternalError(r.Context(), w, "confirm: get", err)
		return
	}

	if listing.status == store.StatusPublished && listing.orderID == req.OrderID {
		a.writePublished(r.Context(), w)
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

	if !a.promoteListingPhotos(r.Context(), w, "confirm", kind, listing.photos) {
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
	a.writePublished(r.Context(), w)
}
