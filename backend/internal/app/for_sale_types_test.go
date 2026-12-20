package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func TestForSaleResponseJSONEmailOption(t *testing.T) {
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
			item := store.ForSaleItem{
				ID:          "market_1",
				Title:       "Sofa",
				PosterEmail: "poster@example.com",
				EmailOption: tt.option,
			}
			resp := toForSaleResponse(item, time.Now())
			if resp.Email != tt.wantEmail {
				t.Fatalf("email = %q, want %q", resp.Email, tt.wantEmail)
			}
			body, err := json.Marshal(resp)
			if err != nil {
				t.Fatal(err)
			}
			text := string(body)
			if strings.Contains(text, "posterEmail") {
				t.Fatalf("public market JSON contains posterEmail: %s", text)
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

func validCreateForSaleRequest() CreateForSaleRequest {
	return CreateForSaleRequest{
		Email:       "seller@example.com",
		EmailOption: "hide",
		Title:       "IKEA Desk",
		Location:    "Seoul",
		Category:    "Furniture",
		Price:       "50000",
		Description: strings.Repeat("a", minBodyLength),
	}
}

func TestCreateForSaleRequestValidateCategories(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		category string
		wantErr  bool
	}{
		{"valid", "Furniture", false},
		{"empty", "", true},
		{"unknown", "Kitchen", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validCreateForSaleRequest()
			req.Category = tt.category
			errs := req.validate()
			if !tt.wantErr && len(errs) != 0 {
				t.Fatalf("want no errors, got %v", errs)
			}
			if tt.wantErr {
				if _, ok := errs["category"]; !ok || len(errs) != 1 {
					t.Fatalf("want only category error, got %v", errs)
				}
			}
		})
	}
}
