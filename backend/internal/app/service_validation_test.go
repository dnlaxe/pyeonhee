package app

import (
	"strings"
	"testing"
)

func validCreateServiceRequest() CreateServiceRequest {
	return CreateServiceRequest{
		Company:      "Seoul Legal Clinic",
		Category:     "Visa & Legal",
		Location:     "Seoul",
		Email:        "owner@example.com",
		ContactEmail: "help@example.com",
		Message:      strings.Repeat("a", minBodyLength),
	}
}

func TestCreateServiceRequestValidateCategories(t *testing.T) {
	t.Parallel()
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

func TestCreateServiceRequestValidateContacts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		modify    func(r *CreateServiceRequest)
		wantField string
	}{
		// Required private receipt email
		{"missing receipt email", func(r *CreateServiceRequest) { r.Email = "" }, "email"},
		{"bad receipt email", func(r *CreateServiceRequest) { r.Email = "name@" }, "email"},
		{"receipt email too long", func(r *CreateServiceRequest) { r.Email = strings.Repeat("a", maxEmailLength) + "@b.co" }, "email"},

		// At-least-one public contact rule
		{"no public contacts", func(r *CreateServiceRequest) { r.ContactEmail = "" }, "contact"},
		{"public contact email only", func(r *CreateServiceRequest) {}, ""},
		{"webpage only", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Webpage = "https://example.com"
		}, ""},
		{"kakaoTalk URL only", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "https://pf.kakao.com/_abc/chat"
		}, ""},
		{"kakaoTalk ID only", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "immikorea"
		}, ""},
		{"kakaoTalk @handle", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "@scmhc"
		}, ""},
		{"kakaoTalk Korean channel ID", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "@서울클리닉"
		}, ""},
		{"kakaoTalk scheme-less pf link", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "pf.kakao.com/_abc/chat"
		}, ""},
		{"kakaoTalk scheme-less open chat", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "open.kakao.com/o/sAbC123"
		}, ""},
		{"kakaoTalk scheme-less qr link", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "qr.kakao.com/talk/abc123"
		}, ""},
		{"kakaoTalk scheme-less kko.to short link", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "kko.to/abc123"
		}, ""},
		{"kakaoTalk scheme-less kko.kakao.com short link", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.KakaoTalk = "kko.kakao.com/abc123"
		}, ""},
		{"whatsApp phone only", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "+82-10-1234-5678"
		}, ""},
		{"whatsApp phone spaces", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "010 1234 5678"
		}, ""},
		{"whatsApp phone parens", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "+1 (555) 123-4567"
		}, ""},
		{"whatsApp phone unicode dashes and nbsp", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "+82\u00a010–1234–5678"
		}, ""},
		{"whatsApp wa.me URL", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "https://wa.me/821012345678"
		}, ""},
		{"whatsApp wa.me URL with query", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "https://wa.me/821012345678?text=Hi"
		}, ""},
		{"whatsApp wa.me slash and query", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "https://www.wa.me/+821012345678/?text=hello"
		}, ""},
		{"whatsApp scheme-less wa.me", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "wa.me/821012345678"
		}, ""},
		{"whatsApp api.whatsapp.com send", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "https://api.whatsapp.com/send/?phone=821012345678&text=Hi&type=phone_number"
		}, ""},
		{"whatsApp scheme-less web.whatsapp.com send", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "web.whatsapp.com/send?phone=%2B821012345678"
		}, ""},
		{"whatsApp business message link", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "https://wa.me/message/ABCDEF123456"
		}, ""},
		{"whatsApp scheme-less qr link", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "wa.me/qr/ABCDEF123456"
		}, ""},
		{"whatsApp group chat link", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "https://chat.whatsapp.com/AbCdEf123456"
		}, ""},
		{"whatsApp scheme-less group invite link", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.WhatsApp = "chat.whatsapp.com/invite/AbCdEf123456"
		}, ""},
		{"instagram @handle only", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "@seoul.clinic"
		}, ""},
		{"instagram bare handle", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "seoul_clinic"
		}, ""},
		{"instagram full URL", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "https://www.instagram.com/seoul_clinic/"
		}, ""},
		{"instagram URL with query", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "https://instagram.com/seoul.clinic?igsh=abc"
		}, ""},
		{"instagram scheme-less URL", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "instagram.com/seoul_clinic"
		}, ""},
		{"instagram scheme-less www URL with query", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "www.instagram.com/seoul_clinic/?hl=en"
		}, ""},
		{"instagram URL with @ in path", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "https://m.instagram.com/@seoul_clinic/"
		}, ""},
		{"instagram short instagr.am URL", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "instagr.am/seoul_clinic"
		}, ""},
		{"instagram URL with hash fragment", func(r *CreateServiceRequest) {
			r.ContactEmail = ""
			r.Instagram = "https://instagram.com/seoul_clinic/#"
		}, ""},

		// Invalid public contactEmail & webpage
		{"bad contact email", func(r *CreateServiceRequest) { r.ContactEmail = "name@" }, "contactEmail"},
		{"contact email too long", func(r *CreateServiceRequest) { r.ContactEmail = strings.Repeat("a", maxEmailLength) + "@b.co" }, "contactEmail"},
		{"webpage javascript scheme", func(r *CreateServiceRequest) { r.Webpage = "javascript:alert(1)" }, "webpage"},
		{"webpage missing scheme", func(r *CreateServiceRequest) { r.Webpage = "example.com" }, "webpage"},
		{"webpage with spaces", func(r *CreateServiceRequest) { r.Webpage = "https://example.com foo" }, "webpage"},
		{"webpage too long", func(r *CreateServiceRequest) {
			r.Webpage = "https://example.com/" + strings.Repeat("a", maxWebpageLength)
		}, "webpage"},

		// Invalid KakaoTalk
		{"kakaoTalk javascript scheme", func(r *CreateServiceRequest) { r.KakaoTalk = "javascript:alert(1)" }, "kakaoTalk"},
		{"kakaoTalk ftp scheme", func(r *CreateServiceRequest) { r.KakaoTalk = "ftp://kakao.com/a" }, "kakaoTalk"},
		{"kakaoTalk bare domain", func(r *CreateServiceRequest) { r.KakaoTalk = "example.com/foo" }, "kakaoTalk"},
		{"kakaoTalk scheme-less missing path", func(r *CreateServiceRequest) { r.KakaoTalk = "pf.kakao.com/" }, "kakaoTalk"},
		{"kakaoTalk empty https host", func(r *CreateServiceRequest) { r.KakaoTalk = "https://" }, "kakaoTalk"},
		{"kakaoTalk spaces", func(r *CreateServiceRequest) { r.KakaoTalk = "my id" }, "kakaoTalk"},
		{"kakaoTalk too short", func(r *CreateServiceRequest) { r.KakaoTalk = "a" }, "kakaoTalk"},
		{"kakaoTalk too long", func(r *CreateServiceRequest) {
			r.KakaoTalk = "https://pf.kakao.com/" + strings.Repeat("a", maxKakaoTalkLength)
		}, "kakaoTalk"},

		// Invalid WhatsApp
		{"whatsApp too few digits", func(r *CreateServiceRequest) { r.WhatsApp = "12345" }, "whatsApp"},
		{"whatsApp too many digits", func(r *CreateServiceRequest) { r.WhatsApp = "+1234567890123456" }, "whatsApp"},
		{"whatsApp letters", func(r *CreateServiceRequest) { r.WhatsApp = "call-1234567" }, "whatsApp"},
		{"whatsApp wrong host", func(r *CreateServiceRequest) { r.WhatsApp = "https://evil.com/821012345678" }, "whatsApp"},
		{"whatsApp send missing phone", func(r *CreateServiceRequest) { r.WhatsApp = "https://api.whatsapp.com/send?text=Hi" }, "whatsApp"},
		{"whatsApp send too few digits", func(r *CreateServiceRequest) { r.WhatsApp = "https://api.whatsapp.com/send?phone=12345" }, "whatsApp"},
		{"whatsApp unknown wa.me path", func(r *CreateServiceRequest) { r.WhatsApp = "https://wa.me/foo/bar123456" }, "whatsApp"},
		{"whatsApp short message code", func(r *CreateServiceRequest) { r.WhatsApp = "https://wa.me/message/abc" }, "whatsApp"},
		{"whatsApp unknown whatsapp.com path", func(r *CreateServiceRequest) { r.WhatsApp = "https://whatsapp.com/about" }, "whatsApp"},
		{"whatsApp javascript scheme", func(r *CreateServiceRequest) { r.WhatsApp = "javascript:1234567" }, "whatsApp"},
		{"whatsApp too long", func(r *CreateServiceRequest) {
			r.WhatsApp = "https://wa.me/821012345678?" + strings.Repeat("a", maxWhatsAppLength)
		}, "whatsApp"},

		// Invalid Instagram
		{"instagram leading dot", func(r *CreateServiceRequest) { r.Instagram = ".clinic" }, "instagram"},
		{"instagram trailing dot", func(r *CreateServiceRequest) { r.Instagram = "clinic." }, "instagram"},
		{"instagram consecutive dots", func(r *CreateServiceRequest) { r.Instagram = "seoul..clinic" }, "instagram"},
		{"instagram handle too long", func(r *CreateServiceRequest) { r.Instagram = strings.Repeat("a", 31) }, "instagram"},
		{"instagram post URL", func(r *CreateServiceRequest) { r.Instagram = "https://instagram.com/p/abc123" }, "instagram"},
		{"instagram reel URL", func(r *CreateServiceRequest) { r.Instagram = "https://instagram.com/reel/abc123" }, "instagram"},
		{"instagram empty path", func(r *CreateServiceRequest) { r.Instagram = "https://instagram.com/" }, "instagram"},
		{"instagram scheme-less evil host", func(r *CreateServiceRequest) { r.Instagram = "evilinstagram.com/seoul_clinic" }, "instagram"},
		{"instagram wrong host", func(r *CreateServiceRequest) { r.Instagram = "https://evil.com/seoul" }, "instagram"},
		{"instagram javascript scheme", func(r *CreateServiceRequest) { r.Instagram = "javascript:alert(1)" }, "instagram"},
		{"instagram too long", func(r *CreateServiceRequest) {
			r.Instagram = "https://instagram.com/a?" + strings.Repeat("a", maxInstagramLength)
		}, "instagram"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validCreateServiceRequest()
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

func TestCreateServiceRequestNormalizeTrimsBeforeValidate(t *testing.T) {
	t.Parallel()
	t.Run("trims messenger fields", func(t *testing.T) {
		req := validCreateServiceRequest()
		req.Email = "  owner@example.com  "
		req.Address = "  123 Teheran-ro, Gangnam-gu  "
		req.ContactEmail = "   "
		req.KakaoTalk = "  immikorea  "
		req.WhatsApp = "  +82-10-1234-5678  "
		req.Instagram = "  @seoul_clinic  "

		req.normalize()
		if errs := req.validate(); len(errs) != 0 {
			t.Fatalf("want no errors, got %v", errs)
		}
		if req.Email != "owner@example.com" || req.Address != "123 Teheran-ro, Gangnam-gu" || req.ContactEmail != "" ||
			req.KakaoTalk != "immikorea" || req.WhatsApp != "+82-10-1234-5678" || req.Instagram != "@seoul_clinic" {
			t.Fatalf("not trimmed: %+v", req)
		}
	})

	t.Run("whitespace-only contacts trigger contact error", func(t *testing.T) {
		req := validCreateServiceRequest()
		req.ContactEmail = "   "
		req.KakaoTalk = "   "

		req.normalize()
		errs := req.validate()
		if _, ok := errs["contact"]; !ok || len(errs) != 1 {
			t.Fatalf("want only contact error, got %v", errs)
		}
	})
}

func TestCreateServiceRequestValidateLocationAndAddress(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		modify    func(r *CreateServiceRequest)
		wantField string
	}{
		{"location at max length", func(r *CreateServiceRequest) { r.Location = strings.Repeat("a", 40) }, ""},
		{"location over max length", func(r *CreateServiceRequest) { r.Location = strings.Repeat("a", 41) }, "location"},
		{"address empty", func(r *CreateServiceRequest) { r.Address = "" }, ""},
		{"address at max length", func(r *CreateServiceRequest) { r.Address = strings.Repeat("a", 200) }, ""},
		{"address over max length", func(r *CreateServiceRequest) { r.Address = strings.Repeat("a", 201) }, "address"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validCreateServiceRequest()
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
