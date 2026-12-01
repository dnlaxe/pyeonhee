package app

import (
	"strings"
	"testing"
)

func validCreateServiceRequest() CreateServiceRequest {
	return CreateServiceRequest{
		Company:  "Seoul Legal Clinic",
		Category: "Visa & Legal",
		Location: "Seoul",
		Email:    "help@example.com",
		Message:  strings.Repeat("a", minBodyLength),
	}
}

func TestCreateServiceRequestValidateCategories(t *testing.T) {
	validCategories := []string{
		"Visa & Legal",
		"Tax & Accounting",
		"Housing",
		"Mental Health",
		"Dental",
		"Medical",
		"Vets & Pets",
		"Hair & Barber",
		"Moving & Home",
		"Other",
	}

	for _, cat := range validCategories {
		t.Run("valid/"+cat, func(t *testing.T) {
			req := validCreateServiceRequest()
			req.Category = cat
			if errs := req.validate(); len(errs) != 0 {
				t.Fatalf("category %q: want no errors, got %v", cat, errs)
			}
		})
	}

	invalidCategories := []string{
		"",
		"Astrology",
		"Visa",
		"Translation",
		"Legal",
		"Banking",
		"Phone & SIM",
		"Moving",
		"Tutoring",
		"Healthcare",
		"Business setup",
	}

	for _, cat := range invalidCategories {
		t.Run("invalid/"+cat, func(t *testing.T) {
			req := validCreateServiceRequest()
			req.Category = cat
			errs := req.validate()
			if _, ok := errs["category"]; !ok || len(errs) != 1 {
				t.Fatalf("category %q: want only %q error, got %v", cat, "category", errs)
			}
		})
	}
}
