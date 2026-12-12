package app

import (
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type ServiceResponse struct {
	ID        string       `json:"id"`
	Company   string       `json:"company"`
	Location  string       `json:"location"`
	Address   string       `json:"address,omitempty"`
	Logo      string       `json:"logo"`
	Blurb     string       `json:"blurb"`
	Contact   string       `json:"contact,omitempty"`
	Webpage   string       `json:"webpage,omitempty"`
	KakaoTalk string       `json:"kakaoTalk,omitempty"`
	WhatsApp  string       `json:"whatsApp,omitempty"`
	Instagram string       `json:"instagram,omitempty"`
	Tags      []string     `json:"tags"`
	Pinned    bool         `json:"pinned"`
	Status    store.Status `json:"status"`
	CreatedAt string       `json:"createdAt"`
}

type CreateServiceRequest struct {
	Company       string      `json:"company"`
	Category      string      `json:"category"`
	Location      string      `json:"location"`
	Address       string      `json:"address,omitempty"`
	Email         string      `json:"email"`
	ContactEmail  string      `json:"contactEmail,omitempty"`
	Webpage       string      `json:"webpage,omitempty"`
	KakaoTalk     string      `json:"kakaoTalk,omitempty"`
	WhatsApp      string      `json:"whatsApp,omitempty"`
	Instagram     string      `json:"instagram,omitempty"`
	Message       string      `json:"message"`
	Logo          *photo.Spec `json:"logo,omitempty"`
	Pinned        bool        `json:"pinned"`
	BotCheckToken string      `json:"botCheckToken"`
}

func toServiceResponse(item store.ServiceItem, now time.Time) ServiceResponse {
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}
	return ServiceResponse{
		ID:        item.ID,
		Company:   item.Company,
		Location:  item.Location,
		Address:   item.Address,
		Logo:      item.Logo,
		Blurb:     item.Blurb,
		Contact:   item.Contact,
		Webpage:   item.Webpage,
		KakaoTalk: item.KakaoTalk,
		WhatsApp:  item.WhatsApp,
		Instagram: item.Instagram,
		Tags:      tags,
		Pinned:    isListingPinned(item.Pinned, item.PinnedUntil, now),
		Status:    item.Status,
		CreatedAt: item.CreatedAt,
	}
}

func (r CreateServiceRequest) toServiceItem(id, logo string, now time.Time) store.ServiceItem {
	return store.ServiceItem{
		PK:          store.ServicePK(id),
		SK:          store.SortKeyMeta,
		EntityType:  store.EntityService,
		ID:          id,
		Company:     r.Company,
		Location:    r.Location,
		Address:     r.Address,
		Logo:        logo,
		Blurb:       r.Message,
		PosterEmail: r.Email,
		Contact:     r.ContactEmail,
		Webpage:     r.Webpage,
		KakaoTalk:   r.KakaoTalk,
		WhatsApp:    r.WhatsApp,
		Instagram:   r.Instagram,
		Tags:        []string{r.Category},
		Pinned:      r.Pinned,
		Status:      store.StatusPending,
		CreatedAt:   now.UTC().Format(time.RFC3339),
		TTL:         now.Add(store.PendingTTL).Unix(),
	}
}
