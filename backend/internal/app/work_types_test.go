package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func TestWorkResponseJSONEmailOption(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		option    store.EmailOption
		wantEmail string
	}{
		{"hide omits poster email", "hide", ""},
		{"show exposes email without posterEmail key", "show", "poster@example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := store.WorkItem{
				ID:          "job_1",
				Title:       "Teacher",
				PosterEmail: "poster@example.com",
				EmailOption: tt.option,
			}
			resp := toWorkResponse(item, time.Now())
			if resp.Email != tt.wantEmail {
				t.Fatalf("email = %q, want %q", resp.Email, tt.wantEmail)
			}
			body, err := json.Marshal(resp)
			if err != nil {
				t.Fatal(err)
			}
			text := string(body)
			if strings.Contains(text, "posterEmail") {
				t.Fatalf("public job JSON contains posterEmail: %s", text)
			}
			if tt.wantEmail == "" && strings.Contains(text, "poster@example.com") {
				t.Fatalf("hidden email leaked into JSON: %s", text)
			}
			if tt.wantEmail != "" && !strings.Contains(text, `"email":"poster@example.com"`) {
				t.Fatalf("shown email missing from JSON: %s", text)
			}
		})
	}
}

func TestCreateWorkRequestToItem(t *testing.T) {
	t.Parallel()
	req := validCreateWorkRequest()
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.FixedZone("KST", 9*60*60))

	item := req.toWorkItem("TESTID", "media/logo.png", now)

	if item.PK != "WORK#TESTID" || item.SK != store.SortKeyMeta || item.ID != "TESTID" {
		t.Fatalf("keys = %q %q %q", item.PK, item.SK, item.ID)
	}
	if item.Logo != "media/logo.png" {
		t.Fatalf("logo = %q", item.Logo)
	}
	if item.EntityType != store.EntityWork {
		t.Fatalf("entityType = %q", item.EntityType)
	}
	if item.Status != store.StatusPending {
		t.Fatalf("status = %q, want pending", item.Status)
	}
	if item.CreatedAt != "2026-10-13T03:00:00Z" {
		t.Fatalf("createdAt = %q, want UTC RFC3339", item.CreatedAt)
	}
	wantTags := []string{"Full-Time", "Teaching", "Hagwon"}
	if !slices.Equal(item.Tags, wantTags) {
		t.Fatalf("tags = %v, want %v", item.Tags, wantTags)
	}
	if item.Korean != "No Korean" {
		t.Fatalf("korean = %q, want %q", item.Korean, "No Korean")
	}

	reqWithKorean := validCreateWorkRequest()
	reqWithKorean.Korean = "Basic (TOPIK 1–2)"
	itemWithKorean := reqWithKorean.toWorkItem("TESTID2", "", now)
	wantTagsWithKorean := []string{"Full-Time", "Teaching", "Hagwon", "Basic (TOPIK 1–2)"}
	if !slices.Equal(itemWithKorean.Tags, wantTagsWithKorean) {
		t.Fatalf("tags = %v, want %v", itemWithKorean.Tags, wantTagsWithKorean)
	}
	if item.PosterEmail != req.Email || item.EmailOption != req.EmailOption {
		t.Fatalf("email fields = %q %q", item.PosterEmail, item.EmailOption)
	}
	if wantTTL := now.Add(store.PendingTTL).Unix(); item.TTL != wantTTL {
		t.Fatalf("ttl = %d, want %d", item.TTL, wantTTL)
	}
}
