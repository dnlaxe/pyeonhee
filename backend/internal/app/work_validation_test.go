package app

import (
	"strings"
	"testing"

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
)

func validCreateWorkRequest() CreateWorkRequest {
	return CreateWorkRequest{
		Email:          "poster@example.com",
		EmailOption:    "hide",
		Title:          "English teacher",
		Location:       "Seoul",
		EmploymentType: "Full-Time",
		Track:          "Teaching",
		Area:           "Hagwon",
		Korean:         "No Korean",
		Description:    strings.Repeat("a", minBodyLength),
	}
}

func TestCreateWorkRequestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		modify    func(r *CreateWorkRequest)
		wantField string
	}{
		{"valid", func(r *CreateWorkRequest) {}, ""},
		{"missing email", func(r *CreateWorkRequest) { r.Email = "" }, "email"},
		{"incomplete email", func(r *CreateWorkRequest) { r.Email = "name@" }, "email"},
		{"email too long", func(r *CreateWorkRequest) { r.Email = strings.Repeat("a", maxEmailLength) + "@b.co" }, "email"},
		{"unknown email option", func(r *CreateWorkRequest) { r.EmailOption = "maybe" }, "emailOption"},
		{"missing title", func(r *CreateWorkRequest) { r.Title = "" }, "title"},
		{"title too short", func(r *CreateWorkRequest) { r.Title = "a" }, "title"},
		{"title too long", func(r *CreateWorkRequest) { r.Title = strings.Repeat("a", maxTitleLength+1) }, "title"},
		{"location too short", func(r *CreateWorkRequest) { r.Location = "a" }, "location"},
		{"unknown employment type", func(r *CreateWorkRequest) { r.EmploymentType = "Astronaut" }, "employmentType"},
		{"old lowercase track", func(r *CreateWorkRequest) { r.Track = "teaching" }, "track"},
		{"area from other track", func(r *CreateWorkRequest) { r.Area = "Tech, IT & Data" }, "area"},
		{"unknown korean level", func(r *CreateWorkRequest) { r.Korean = "no korean lol" }, "korean"},
		{"short description", func(r *CreateWorkRequest) { r.Description = "too short" }, "description"},
		{"korean description counts characters", func(r *CreateWorkRequest) { r.Description = strings.Repeat("가", 20) }, "description"},
		{"bad logo type", func(r *CreateWorkRequest) { r.Logo = &photo.Spec{ContentType: "image/gif", ContentLength: 100} }, "logo"},
		{"oversized logo", func(r *CreateWorkRequest) {
			r.Logo = &photo.Spec{ContentType: "image/png", ContentLength: photo.MaxBytes + 1}
		}, "logo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validCreateWorkRequest()
			tt.modify(&req)
			errs := req.validate()

			if tt.wantField == "" {
				if len(errs) != 0 {
					t.Fatalf("want no errors, got %v", errs)
				}
				return
			}
			if _, ok := errs[tt.wantField]; !ok || len(errs) != 1 {
				t.Fatalf("want only %q error, got %v", tt.wantField, errs)
			}
		})
	}
}

func TestCreateWorkRequestNormalizeTrimsBeforeValidate(t *testing.T) {
	t.Parallel()
	req := validCreateWorkRequest()
	req.Title = "   "
	req.Email = "  poster@example.com  "

	req.normalize()
	errs := req.validate()

	if _, ok := errs["title"]; !ok {
		t.Fatalf("whitespace-only title should fail, got %v", errs)
	}
	if req.Email != "poster@example.com" {
		t.Fatalf("email not trimmed: %q", req.Email)
	}
}

func TestCreateWorkRequestValidateOptions(t *testing.T) {
	t.Parallel()
	validEmploymentTypes := []string{
		"Full-Time",
		"Part-Time",
		"Contract / Camp",
		"Freelance / Gig",
		"Internship",
	}
	for _, emp := range validEmploymentTypes {
		t.Run("employment/valid/"+emp, func(t *testing.T) {
			req := validCreateWorkRequest()
			req.EmploymentType = emp
			if errs := req.validate(); len(errs) != 0 {
				t.Fatalf("employmentType %q: want no errors, got %v", emp, errs)
			}
		})
	}
	for _, emp := range []string{"Full Time", "Part Time"} {
		t.Run("employment/invalid/"+emp, func(t *testing.T) {
			req := validCreateWorkRequest()
			req.EmploymentType = emp
			errs := req.validate()
			if _, ok := errs["employmentType"]; !ok || len(errs) != 1 {
				t.Fatalf("employmentType %q: want only employmentType error, got %v", emp, errs)
			}
		})
	}

	validTeachingAreas := []string{
		"Hagwon",
		"Public School",
		"International & Private School",
		"University & College",
		"Adult & Corporate",
		"Online Teaching",
		"Tutoring & Test Prep",
		"Other",
	}
	for _, area := range validTeachingAreas {
		t.Run("teaching/valid/"+area, func(t *testing.T) {
			req := validCreateWorkRequest()
			req.Track = "Teaching"
			req.Area = area
			if errs := req.validate(); len(errs) != 0 {
				t.Fatalf("teaching area %q: want no errors, got %v", area, errs)
			}
		})
	}
	for _, area := range []string{"English Teaching", "Kindergarten", "High School", "Private Tutoring"} {
		t.Run("teaching/invalid/"+area, func(t *testing.T) {
			req := validCreateWorkRequest()
			req.Track = "Teaching"
			req.Area = area
			errs := req.validate()
			if _, ok := errs["area"]; !ok || len(errs) != 1 {
				t.Fatalf("teaching area %q: want only area error, got %v", area, errs)
			}
		})
	}

	validNonTeachingAreas := []string{
		"Tech, IT & Data",
		"Sales, Trade & Biz Dev",
		"Marketing & PR",
		"Translation & Localization",
		"Design & Creative",
		"Media, Modeling & Talent",
		"Hospitality & F&B",
		"Customer Service & Support",
		"Operations, Admin & Finance",
		"Other",
	}
	for _, area := range validNonTeachingAreas {
		t.Run("non-teaching/valid/"+area, func(t *testing.T) {
			req := validCreateWorkRequest()
			req.Track = "Non-teaching"
			req.Area = area
			if errs := req.validate(); len(errs) != 0 {
				t.Fatalf("non-teaching area %q: want no errors, got %v", area, errs)
			}
		})
	}
	for _, area := range []string{"Front End", "Back End", "Accounting", "Sports"} {
		t.Run("non-teaching/invalid/"+area, func(t *testing.T) {
			req := validCreateWorkRequest()
			req.Track = "Non-teaching"
			req.Area = area
			errs := req.validate()
			if _, ok := errs["area"]; !ok || len(errs) != 1 {
				t.Fatalf("non-teaching area %q: want only area error, got %v", area, errs)
			}
		})
	}

	validKoreanLevels := []string{
		"No Korean",
		"Basic (TOPIK 1–2)",
		"Conversational (TOPIK 3–4)",
		"Fluent (TOPIK 5–6)",
	}
	for _, level := range validKoreanLevels {
		t.Run("korean/valid/"+level, func(t *testing.T) {
			req := validCreateWorkRequest()
			req.Korean = level
			if errs := req.validate(); len(errs) != 0 {
				t.Fatalf("korean %q: want no errors, got %v", level, errs)
			}
		})
	}
	for _, level := range []string{"No Korean required", "Fluent Korean required"} {
		t.Run("korean/invalid/"+level, func(t *testing.T) {
			req := validCreateWorkRequest()
			req.Korean = level
			errs := req.validate()
			if _, ok := errs["korean"]; !ok || len(errs) != 1 {
				t.Fatalf("korean %q: want only korean error, got %v", level, errs)
			}
		})
	}
}
