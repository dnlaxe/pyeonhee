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

	"github.com/dnlaxe/pyeonhee/backend/internal/notify"
	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/spamcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

const (
	spamBlockedCode    = "spam_blocked"
	spamBlockedMessage = "This listing could not be published because it was flagged by our automated spam check."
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
	fields  []spamcheck.Field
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
	images, ok := a.checkListingPhotos(r.Context(), w, "publish", listing.photos)
	if !ok {
		return
	}
	if !a.checkListingSpam(r.Context(), w, req.Kind, listing, images) {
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
		fields := []spamcheck.Field{
			{Name: "title", Value: item.Title},
			{Name: "location", Value: item.Location},
			{Name: "employmentType", Value: item.EmploymentType},
			{Name: "track", Value: item.Track},
			{Name: "area", Value: item.Area},
			{Name: "korean", Value: item.Korean},
			{Name: "tags", Value: strings.Join(item.Tags, ", ")},
			{Name: "description", Value: item.Description},
		}
		return publishListingInfo{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: item.PosterEmail, title: item.Title, fields: fields, photos: photos, ttl: item.TTL}, nil
	case store.EntityForSale:
		item, err := a.store.GetForSale(ctx, id)
		if err != nil {
			return publishListingInfo{}, err
		}
		fields := []spamcheck.Field{
			{Name: "title", Value: item.Title},
			{Name: "location", Value: item.Location},
			{Name: "price", Value: item.Price},
			{Name: "tags", Value: strings.Join(item.Tags, ", ")},
			{Name: "description", Value: item.Description},
		}
		return publishListingInfo{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: item.PosterEmail, title: item.Title, fields: fields, photos: item.Images, ttl: item.TTL}, nil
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
		fields := []spamcheck.Field{
			{Name: "company", Value: item.Company},
			{Name: "location", Value: item.Location},
			{Name: "address", Value: item.Address},
			{Name: "tags", Value: strings.Join(item.Tags, ", ")},
			{Name: "blurb", Value: item.Blurb},
			{Name: "webpage", Value: item.Webpage},
			{Name: "kakaoTalk", Value: item.KakaoTalk},
			{Name: "whatsApp", Value: item.WhatsApp},
			{Name: "instagram", Value: item.Instagram},
		}
		return publishListingInfo{id: item.ID, status: item.Status, pinned: item.Pinned, orderID: item.OrderID, amount: item.Amount, email: email, title: item.Company, fields: fields, photos: photos, ttl: item.TTL}, nil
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

func (a *App) checkListingPhotos(ctx context.Context, w http.ResponseWriter, op string, photos []string) ([]photo.Image, bool) {
	if len(photos) == 0 {
		return nil, true
	}
	if a.photos == nil {
		a.writeInternalError(ctx, w, op, errors.New("UPLOADS_BUCKET not set"))
		return nil, false
	}
	images := make([]photo.Image, 0, len(photos))
	for _, key := range photos {
		img, err := a.photos.CheckUpload(ctx, key)
		if err != nil {
			if errors.Is(err, photo.ErrBadPhoto) {
				http.Error(w, "photo upload missing", http.StatusUnprocessableEntity)
				return nil, false
			}
			a.writeInternalError(ctx, w, op+": photo", err)
			return nil, false
		}
		images = append(images, img)
	}
	return images, true
}

func (a *App) checkListingSpam(ctx context.Context, w http.ResponseWriter, kind store.EntityType, listing publishListingInfo, images []photo.Image) bool {
	spamImages := make([]spamcheck.Image, 0, len(images))
	for _, img := range images {
		if len(img.Bytes) == 0 {
			continue
		}
		spamImages = append(spamImages, spamcheck.Image{
			Format: spamcheck.ImageFormat(img.Format),
			Bytes:  img.Bytes,
		})
	}

	res, err := a.spamCheck.Check(ctx, spamcheck.Input{
		Kind:   string(kind),
		Fields: listing.fields,
		Images: spamImages,
	})
	if err != nil {
		a.log.ErrorContext(ctx, "spam check failed, allowing listing", "kind", kind, "listing_id", listing.id, "err", err)
		if notifyErr := a.notifier.NotifySpamFlag(ctx, notify.SpamAlert{
			ListingKind:  string(kind),
			ListingID:    listing.id,
			ListingTitle: listing.title,
			ListingURL:   a.listingURL(kind, listing.id),
			Decision:     "error",
			Err:          err.Error(),
		}); notifyErr != nil {
			a.log.ErrorContext(ctx, "send spam error alert failed", "kind", kind, "listing_id", listing.id, "err", notifyErr)
		}
		return true
	}

	switch res.Decision {
	case spamcheck.DecisionBlock:
		a.log.WarnContext(ctx, "listing blocked by spam check", "kind", kind, "listing_id", listing.id, "confidence", res.Confidence, "reason", res.Reason)
		a.writeJSON(ctx, w, http.StatusUnprocessableEntity, map[string]string{
			"code":    spamBlockedCode,
			"message": spamBlockedMessage,
		})
		return false
	case spamcheck.DecisionReview:
		a.log.WarnContext(ctx, "listing flagged for review by spam check", "kind", kind, "listing_id", listing.id, "confidence", res.Confidence, "reason", res.Reason)
		if notifyErr := a.notifier.NotifySpamFlag(ctx, notify.SpamAlert{
			ListingKind:  string(kind),
			ListingID:    listing.id,
			ListingTitle: listing.title,
			ListingURL:   a.listingURL(kind, listing.id),
			Decision:     string(res.Decision),
			Confidence:   res.Confidence,
			Reason:       res.Reason,
		}); notifyErr != nil {
			a.log.ErrorContext(ctx, "send spam review alert failed", "kind", kind, "listing_id", listing.id, "err", notifyErr)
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

func (a *App) listingURL(kind store.EntityType, id string) string {
	base := strings.TrimRight(a.siteURL, "/")
	switch kind {
	case store.EntityWork:
		return base + "/work/" + id
	case store.EntityForSale:
		return base + "/for-sale/" + id
	case store.EntityService:
		return base + "/services/" + id
	default:
		return base
	}
}

func (a *App) sendPublishedEmail(ctx context.Context, kind store.EntityType, listing publishListingInfo, manageToken string) {
	base := strings.TrimRight(a.siteURL, "/")
	link := a.listingURL(kind, listing.id)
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
