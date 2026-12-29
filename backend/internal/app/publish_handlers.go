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

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type listingRef struct {
	Kind store.EntityType `json:"kind"`
	ID   string           `json:"id"`
}

type publishListingInfo struct {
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

func (a *App) publishListing(w http.ResponseWriter, r *http.Request) {
	if a.postingPaused {
		http.Error(w, "posting is temporarily paused", http.StatusServiceUnavailable)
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
	pk, ok := listingPK(req.Kind, req.ID)
	if !ok {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	listing, err := a.getListingForPublish(r.Context(), req.Kind, req.ID)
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
		a.writePublished(r.Context(), w)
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
	if !a.promoteListingPhotos(r.Context(), w, "publish", req.Kind, listing.photos) {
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
	a.writePublished(r.Context(), w)
}

func (a *App) getListingForPublish(ctx context.Context, kind store.EntityType, id string) (publishListingInfo, error) {
	switch kind {
	case store.EntityWork:
		item, err := a.store.GetWork(ctx, id)
		if err != nil {
			return publishListingInfo{}, err
		}
		var photos []string
		if item.Logo != "" {
			photos = []string{item.Logo}
		}
		return publishListingInfo{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: item.PosterEmail, title: item.Title, photos: photos, ttl: item.TTL}, nil
	case store.EntityForSale:
		item, err := a.store.GetForSale(ctx, id)
		if err != nil {
			return publishListingInfo{}, err
		}
		return publishListingInfo{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: item.PosterEmail, title: item.Title, photos: item.Images, ttl: item.TTL}, nil
	case store.EntityService:
		item, err := a.store.GetService(ctx, id)
		if err != nil {
			return publishListingInfo{}, err
		}
		var photos []string
		if item.Logo != "" {
			photos = []string{item.Logo}
		}
		email := cmp.Or(item.PosterEmail, item.Contact)
		return publishListingInfo{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: email, title: item.Company, photos: photos, ttl: item.TTL}, nil
	default:
		return publishListingInfo{}, store.ErrNotFound
	}
}

func hashManageToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func publishParams(kind store.EntityType, now time.Time, pinned bool, manageTokenHash string) store.PublishParams {
	var dur time.Duration
	switch kind {
	case store.EntityWork:
		dur = store.WorkListingDuration
	case store.EntityForSale:
		dur = store.ForSaleListingDuration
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
	case store.EntityWork:
		return store.WorkPK(id), true
	case store.EntityForSale:
		return store.ForSalePK(id), true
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
		if _, err := a.photos.CheckUpload(ctx, key); err != nil {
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

func photoRetention(kind store.EntityType) photo.Retention {
	switch kind {
	case store.EntityForSale:
		return photo.Retention14d
	case store.EntityWork:
		return photo.Retention60d
	case store.EntityService:
		return photo.Retention180d
	default:
		return ""
	}
}

func (a *App) promoteListingPhotos(ctx context.Context, w http.ResponseWriter, op string, kind store.EntityType, photos []string) bool {
	if len(photos) == 0 {
		return true
	}
	if a.photos == nil {
		a.writeInternalError(ctx, w, op, errors.New("UPLOADS_BUCKET not set"))
		return false
	}
	retention := photoRetention(kind)
	for _, key := range photos {
		if err := a.photos.Promote(ctx, key, retention); err != nil {
			if errors.Is(err, photo.ErrBadPhoto) {
				http.Error(w, "photo upload invalid", http.StatusUnprocessableEntity)
				return false
			}
			a.writeInternalError(ctx, w, op+": promote photo", err)
			return false
		}
	}
	return true
}

func (a *App) sendPublishedEmail(ctx context.Context, kind store.EntityType, listing publishListingInfo, manageToken string) {
	base := strings.TrimRight(a.siteURL, "/")
	var link string
	switch kind {
	case store.EntityWork:
		link = base + "/work/" + listing.id
	case store.EntityForSale:
		link = base + "/for-sale/" + listing.id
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

func (a *App) writePublished(ctx context.Context, w http.ResponseWriter) {
	a.writeJSON(ctx, w, http.StatusOK, map[string]store.Status{"status": store.StatusPublished})
}
