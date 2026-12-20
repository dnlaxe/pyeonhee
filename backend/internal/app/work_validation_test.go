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
		{"valid non-teaching track", func(r *CreateWorkRequest) { r.Track = "Non-teaching"; r.Area = "Tech, IT & Data" }, ""},
		{"non-teaching area from teaching track", func(r *CreateWorkRequest) { r.Track = "Non-teaching"; r.Area = "Hagwon" }, "area"},
		{"unknown korean level", func(r *CreateWorkRequest) { r.Korean = "no korean lol" }, "korean"},
		{"short description", func(r *CreateWorkRequest) { r.Description = "too short" }, "description"},
		{"korean description counts characters", func(r *CreateWorkRequest) { r.Description = strings.Repeat("가", 20) }, "description"},
		{"bad logo type", func(r *CreateWorkRequest) { r.Logo = &photo.Spec{ContentType: "image/gif", ContentLength: 100} }, "logo"},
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
