package app

import (
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type WorkResponse struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Location    string       `json:"location"`
	Description string       `json:"description"`
	Tags        []string     `json:"tags"`
	Logo        string       `json:"logo,omitempty"`
	Pinned      bool         `json:"pinned"`
	Email       string       `json:"email,omitempty"`
	Status      store.Status `json:"status"`
	CreatedAt   string       `json:"createdAt"`
}

type CreateWorkRequest struct {
	Email          string            `json:"email"`
	EmailOption    store.EmailOption `json:"emailOption"`
	Title          string            `json:"title"`
	Location       string            `json:"location"`
	EmploymentType string            `json:"employmentType"`
	Logo           *photo.Spec       `json:"logo,omitempty"`
	Track          string            `json:"track"`
	Area           string            `json:"area"`
	Korean         string            `json:"korean"`
	Description    string            `json:"description"`
	Pinned         bool              `json:"pinned"`
	BotCheckToken  string            `json:"botCheckToken"`
}

func toWorkResponse(item store.WorkItem, now time.Time) WorkResponse {
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}
	work := WorkResponse{
		ID:          item.ID,
		Title:       item.Title,
		Location:    item.Location,
		Description: item.Description,
		Tags:        tags,
		Logo:        item.Logo,
		Pinned:      isListingPinned(item.Pinned, item.PinnedUntil, now),
		Status:      item.Status,
		CreatedAt:   item.CreatedAt,
	}
	if item.EmailOption == store.EmailOptionShow {
		work.Email = item.PosterEmail
	}
	return work
}

func (r CreateWorkRequest) toWorkItem(id, logo string, now time.Time) store.WorkItem {
	tags := []string{r.EmploymentType, r.Track, r.Area}
	if r.Korean != "" && r.Korean != "No Korean" {
		tags = append(tags, r.Korean)
	}
	return store.WorkItem{
		PK:             store.WorkPK(id),
		SK:             store.SortKeyMeta,
		EntityType:     store.EntityWork,
		ID:             id,
		Title:          r.Title,
		Location:       r.Location,
		EmploymentType: r.EmploymentType,
		Track:          r.Track,
		Area:           r.Area,
		Logo:           logo,
		Korean:         r.Korean,
		Description:    r.Description,
		Tags:           tags,
		Pinned:         r.Pinned,
		Status:         store.StatusPending,
		CreatedAt:      now.UTC().Format(time.RFC3339),
		PosterEmail:    r.Email,
		EmailOption:    r.EmailOption,
		TTL:            now.Add(store.PendingTTL).Unix(),
	}
}
