package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func TestMarketJSONOmitsPosterEmail(t *testing.T) {
	t.Parallel()
	item := store.ForSaleItem{
		ID:          "market_1",
		Title:       "Sofa",
		PosterEmail: "poster@example.com",
		EmailOption: "hide",
	}

	market := toForSaleResponse(item, time.Now())
	if market.Email != "" {
		t.Fatalf("hide market item has email %q", market.Email)
	}

	body, err := json.Marshal(market)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if strings.Contains(text, "poster@example.com") || strings.Contains(text, "posterEmail") {
		t.Fatalf("public market JSON contains the address: %s", text)
	}
}

func TestMarketJSONIncludesEmailWhenShown(t *testing.T) {
	t.Parallel()
	item := store.ForSaleItem{
		ID:          "market_1",
		Title:       "Sofa",
		PosterEmail: "poster@example.com",
		EmailOption: "show",
	}

	market := toForSaleResponse(item, time.Now())
	if market.Email != "poster@example.com" {
		t.Fatalf("email = %q", market.Email)
	}

	body, err := json.Marshal(market)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "posterEmail") {
		t.Fatalf("public market JSON contains posterEmail: %s", body)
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

func TestCreateForSaleRequestToItem(t *testing.T) {
	t.Parallel()
	req := validCreateForSaleRequest()
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)

	item := req.toForSaleItem("M1", []string{"media/1.jpg"}, now)

	wantTags := []string{"Furniture"}
	if !slices.Equal(item.Tags, wantTags) {
		t.Fatalf("tags = %v, want %v", item.Tags, wantTags)
	}
}

func TestCreateForSaleRequestValidateCategories(t *testing.T) {
	t.Parallel()
	validCategories := []string{
		"Furniture",
		"Appliances",
		"Electronics",
		"Home & Kitchen",
		"Clothing & Accessories",
		"Bikes & Vehicles",
		"Sports & Outdoors",
		"Books, Music & Hobbies",
		"Baby & Kids",
		"Other",
	}
	for _, cat := range validCategories {
		t.Run("valid/"+cat, func(t *testing.T) {
			req := validCreateForSaleRequest()
			req.Category = cat
			if errs := req.validate(); len(errs) != 0 {
				t.Fatalf("category %q: want no errors, got %v", cat, errs)
			}
		})
	}

	invalidCategories := []string{"", "Kitchen", "Clothing", "Books", "Sports"}
	for _, cat := range invalidCategories {
		t.Run("invalid/"+cat, func(t *testing.T) {
			req := validCreateForSaleRequest()
			req.Category = cat
			errs := req.validate()
			if _, ok := errs["category"]; !ok || len(errs) != 1 {
				t.Fatalf("category %q: want only category error, got %v", cat, errs)
			}
		})
	}
}
