package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func TestCreateServiceRequestToItem(t *testing.T) {
	t.Parallel()
	req := validCreateServiceRequest()
	req.Address = "123 Teheran-ro, Gangnam-gu, Seoul"
	req.Webpage = "https://example.com"
	req.KakaoTalk = "https://pf.kakao.com/_abc"
	req.WhatsApp = "+82-10-1234-5678"
	req.Instagram = "@seoullegal"
	req.Pinned = true
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.FixedZone("KST", 9*60*60))

	item := req.toServiceItem("SVC1", "media/logo.png", now)

	if item.PK != "SERVICE#SVC1" || item.SK != store.SortKeyMeta || item.ID != "SVC1" {
		t.Fatalf("keys = %q %q %q", item.PK, item.SK, item.ID)
	}
	if item.EntityType != store.EntityService || item.Status != store.StatusPending {
		t.Fatalf("entity/status = %q %q", item.EntityType, item.Status)
	}
	if item.CreatedAt != "2026-10-13T03:00:00Z" {
		t.Fatalf("createdAt = %q, want UTC RFC3339", item.CreatedAt)
	}
	if !slices.Equal(item.Tags, []string{"Visa & Legal"}) {
		t.Fatalf("tags = %v", item.Tags)
	}
	if item.PosterEmail != req.Email || item.Contact != req.ContactEmail ||
		item.Address != req.Address ||
		item.Webpage != req.Webpage ||
		item.KakaoTalk != req.KakaoTalk || item.WhatsApp != req.WhatsApp || item.Instagram != req.Instagram {
		t.Fatalf("contacts = %+v", item)
	}
	if !item.Pinned {
		t.Fatal("expected item.Pinned to be true")
	}
	if wantTTL := now.Add(store.PendingTTL).Unix(); item.TTL != wantTTL {
		t.Fatalf("ttl = %d, want %d", item.TTL, wantTTL)
	}
}

func TestServiceResponseJSON(t *testing.T) {
	t.Parallel()
	t.Run("includes populated messenger contacts", func(t *testing.T) {
		resp := toServiceResponse(store.ServiceItem{
			ID:          "svc1",
			Company:     "Seoul Legal Clinic",
			Location:    "Seoul",
			Address:     "123 Teheran-ro, Gangnam-gu, Seoul",
			PosterEmail: "private-receipt@example.com",
			Contact:     "help@example.com",
			Webpage:     "https://example.com",
			KakaoTalk:   "immikorea",
			WhatsApp:    "+82-10-1234-5678",
			Instagram:   "@seoullegal",
			Tags:        []string{"Visa & Legal"},
			Pinned:      true,
		}, time.Now())

		body, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		for _, want := range []string{
			`"address":"123 Teheran-ro, Gangnam-gu, Seoul"`,
			`"contact":"help@example.com"`,
			`"webpage":"https://example.com"`,
			`"kakaoTalk":"immikorea"`,
			`"whatsApp":"+82-10-1234-5678"`,
			`"instagram":"@seoullegal"`,
			`"pinned":true`,
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("json %s missing %s", text, want)
			}
		}
		if strings.Contains(text, "private-receipt@example.com") || strings.Contains(text, "posterEmail") {
			t.Fatalf("public service JSON leaked posterEmail: %s", text)
		}
	})

	t.Run("omits empty optional contacts", func(t *testing.T) {
		resp := toServiceResponse(store.ServiceItem{ID: "svc1", Company: "Seoul Legal Clinic"}, time.Now())
		body, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		for _, absent := range []string{`"address"`, `"contact"`, `"webpage"`, `"kakaoTalk"`, `"whatsApp"`, `"instagram"`} {
			if strings.Contains(text, absent) {
				t.Fatalf("json %s should omit %s", text, absent)
			}
		}
		if !strings.Contains(text, `"tags":[]`) {
			t.Fatalf("json %s should serialize nil tags as []", text)
		}
		if !strings.Contains(text, `"pinned":false`) {
			t.Fatalf("json %s should include pinned:false", text)
		}
	})
}
