package app

import (
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type ForSaleResponse struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Location    string       `json:"location"`
	Price       string       `json:"price"`
	Description string       `json:"description"`
	Images      []string     `json:"images"`
	Tags        []string     `json:"tags"`
	Email       string       `json:"email,omitempty"`
	Pinned      bool         `json:"pinned"`
	Status      store.Status `json:"status"`
	CreatedAt   string       `json:"createdAt"`
}

type CreateForSaleRequest struct {
	Email         string            `json:"email"`
	EmailOption   store.EmailOption `json:"emailOption"`
	Title         string            `json:"title"`
	Location      string            `json:"location"`
	Category      string            `json:"category"`
	Price         string            `json:"price"`
	Description   string            `json:"description"`
	Images        []photo.Spec      `json:"images,omitempty"`
	Pinned        bool              `json:"pinned"`
	BotCheckToken string            `json:"botCheckToken"`
}

func toForSaleResponse(item store.ForSaleItem, now time.Time) ForSaleResponse {
	images := item.Images
	if images == nil {
		images = []string{}
	}
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}
	forSale := ForSaleResponse{
		ID:          item.ID,
		Title:       item.Title,
		Location:    item.Location,
		Price:       item.Price,
		Description: item.Description,
		Images:      images,
		Tags:        tags,
		Pinned:      isListingPinned(item.Pinned, item.PinnedUntil, now),
		Status:      item.Status,
		CreatedAt:   item.CreatedAt,
	}
	if item.EmailOption == store.EmailOptionShow {
		forSale.Email = item.PosterEmail
	}
	return forSale
}

func (r CreateForSaleRequest) toForSaleItem(id string, images []string, now time.Time) store.ForSaleItem {
	return store.ForSaleItem{
		PK:          store.ForSalePK(id),
		SK:          store.SortKeyMeta,
		EntityType:  store.EntityForSale,
		ID:          id,
		Title:       r.Title,
		Location:    r.Location,
		Price:       r.Price,
		Description: r.Description,
		Images:      images,
		Tags:        []string{r.Category},
		PosterEmail: r.Email,
		EmailOption: r.EmailOption,
		Pinned:      r.Pinned,
		Status:      store.StatusPending,
		CreatedAt:   now.UTC().Format(time.RFC3339),
		TTL:         now.Add(store.PendingTTL).Unix(),
	}
}
