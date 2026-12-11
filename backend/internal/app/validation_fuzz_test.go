package app

import (
	"strings"
	"testing"
)

func FuzzValidateServiceContacts(f *testing.F) {
	seeds := []string{
		"",
		"immikorea",
		"@서울클리닉",
		"https://pf.kakao.com/_abc",
		"+82-10-1234-5678",
		"https://wa.me/821012345678?text=Hi",
		"@seoul.clinic",
		"https://instagram.com/seoul_clinic/",
		"javascript:alert(1)",
		"seoul..clinic",
		strings.Repeat("a", 600),
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		trimmed := strings.TrimSpace(raw)
		isJS := strings.HasPrefix(strings.ToLower(trimmed), "javascript:")

		if isValidKakaoTalk(trimmed) && isJS {
			t.Fatalf("isValidKakaoTalk accepted javascript scheme: %q", trimmed)
		}
		if isValidWhatsApp(trimmed) && isJS {
			t.Fatalf("isValidWhatsApp accepted javascript scheme: %q", trimmed)
		}
		if isValidInstagram(trimmed) {
			if isJS {
				t.Fatalf("isValidInstagram accepted javascript scheme: %q", trimmed)
			}
			if strings.Contains(trimmed, "..") {
				t.Fatalf("isValidInstagram accepted consecutive dots: %q", trimmed)
			}
		}

		req := validCreateServiceRequest()
		req.ContactEmail = ""
		req.Webpage = raw
		req.KakaoTalk = raw
		req.WhatsApp = raw
		req.Instagram = raw
		req.normalize()
		_ = req.validate()
	})
}

func FuzzValidateWorkAndForSale(f *testing.F) {
	f.Add("poster@example.com", "English Teacher", "Seoul", strings.Repeat("a", minBodyLength))
	f.Add("", " ", "가", "short")
	f.Add("bad@", strings.Repeat("한", 200), "Busan", strings.Repeat("x", maxBodyLength+10))

	f.Fuzz(func(t *testing.T, email, title, location, desc string) {
		job := validCreateWorkRequest()
		job.Email, job.Title, job.Location, job.Description = email, title, location, desc
		job.normalize()
		_ = job.validate()

		mkt := validCreateForSaleRequest()
		mkt.Email, mkt.Title, mkt.Location, mkt.Description = email, title, location, desc
		mkt.normalize()
		_ = mkt.validate()
	})
}
