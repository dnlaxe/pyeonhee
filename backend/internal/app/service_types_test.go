package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func TestCreateServiceRequestToItem(t *testing.T) {
	t.Parallel()
	req := validCreateServiceRequest()
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.FixedZone("KST", 9*60*60))

	item := req.toServiceItem("SVC1", "media/logo.png", now)

	if item.Status != store.StatusPending {
		t.Fatalf("status = %q, want %q", item.Status, store.StatusPending)
	}
	if item.CreatedAt != "2026-10-13T03:00:00Z" {
		t.Fatalf("createdAt = %q, want UTC RFC3339", item.CreatedAt)
	}
	if wantTTL := now.Add(store.PendingTTL).Unix(); item.TTL != wantTTL {
		t.Fatalf("ttl = %d, want %d", item.TTL, wantTTL)
	}
}

func TestServiceResponseJSON(t *testing.T) {
	t.Parallel()
	t.Run("never leaks posterEmail", func(t *testing.T) {
		resp := toServiceResponse(store.ServiceItem{
			ID:          "svc1",
			Company:     "Seoul Legal Clinic",
			PosterEmail: "private-receipt@example.com",
			Contact:     "help@example.com",
		}, time.Now())

		body, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if strings.Contains(text, "private-receipt@example.com") || strings.Contains(text, "posterEmail") {
			t.Fatalf("public service JSON leaked posterEmail: %s", text)
		}
	})

	t.Run("serializes nil tags as empty JSON array", func(t *testing.T) {
		resp := toServiceResponse(store.ServiceItem{ID: "svc1", Company: "Seoul Legal Clinic"}, time.Now())
		body, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"tags":[]`) {
			t.Fatalf("json %s should serialize nil tags as []", body)
		}
	})
}
