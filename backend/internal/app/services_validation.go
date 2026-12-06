package app

import (
	"slices"
	"strings"
	"unicode/utf8"
)

func (r *CreateServiceRequest) normalize() {
	r.Company = strings.TrimSpace(r.Company)
	r.Category = strings.TrimSpace(r.Category)
	r.Location = strings.TrimSpace(r.Location)
	r.Email = strings.TrimSpace(r.Email)
	r.ContactEmail = strings.TrimSpace(r.ContactEmail)
	r.Webpage = strings.TrimSpace(r.Webpage)
	r.KakaoTalk = strings.TrimSpace(r.KakaoTalk)
	r.WhatsApp = strings.TrimSpace(r.WhatsApp)
	r.Instagram = strings.TrimSpace(r.Instagram)
	r.Message = strings.TrimSpace(r.Message)
	if r.Logo != nil {
		r.Logo.ContentType = strings.TrimSpace(r.Logo.ContentType)
	}
}

func (r CreateServiceRequest) validate() map[string]string {
	errs := map[string]string{}

	companyLen := utf8.RuneCountInString(r.Company)
	switch {
	case companyLen == 0:
		errs["company"] = "Add a company name."
	case companyLen < minTitleLength:
		errs["company"] = "Make the company name a little longer."
	case companyLen > maxTitleLength:
		errs["company"] = "Shorten the company name."
	}

	if !slices.Contains(serviceCategories, r.Category) {
		errs["category"] = "Choose a service."
	}

	locationLen := utf8.RuneCountInString(r.Location)
	switch {
	case locationLen == 0:
		errs["location"] = "Add a location."
	case locationLen < minLocationLength:
		errs["location"] = "Make the location a little longer."
	case locationLen > maxLocationLength:
		errs["location"] = "Shorten the location."
	}

	if r.Email == "" {
		errs["email"] = "Enter an email address."
	} else if utf8.RuneCountInString(r.Email) > maxEmailLength {
		errs["email"] = "Shorten the email address."
	} else if !emailPattern.MatchString(r.Email) {
		errs["email"] = "Enter a full email address, like name@example.com."
	}

	if r.ContactEmail != "" {
		if utf8.RuneCountInString(r.ContactEmail) > maxEmailLength {
			errs["contactEmail"] = "Shorten the email address."
		} else if !emailPattern.MatchString(r.ContactEmail) {
			errs["contactEmail"] = "Enter a full email address, like name@example.com."
		}
	}

	if r.Webpage != "" {
		if utf8.RuneCountInString(r.Webpage) > maxWebpageLength {
			errs["webpage"] = "Shorten the link."
		} else if !webpagePattern.MatchString(r.Webpage) {
			errs["webpage"] = "Enter a full link, like https://example.com."
		}
	}

	if r.KakaoTalk != "" {
		if utf8.RuneCountInString(r.KakaoTalk) > maxKakaoTalkLength {
			errs["kakaoTalk"] = "Shorten the KakaoTalk ID or link."
		} else if !isValidKakaoTalk(r.KakaoTalk) {
			errs["kakaoTalk"] = "Enter a KakaoTalk ID (like immikorea) or a full https:// link."
		}
	}

	if r.WhatsApp != "" {
		if utf8.RuneCountInString(r.WhatsApp) > maxWhatsAppLength {
			errs["whatsApp"] = "Shorten the WhatsApp number or link."
		} else if !isValidWhatsApp(r.WhatsApp) {
			errs["whatsApp"] = "Enter a phone number (like +82-10-1234-5678) or a wa.me link."
		}
	}

	if r.Instagram != "" {
		if utf8.RuneCountInString(r.Instagram) > maxInstagramLength {
			errs["instagram"] = "Shorten the Instagram handle or link."
		} else if !isValidInstagram(r.Instagram) {
			errs["instagram"] = "Enter an Instagram handle (like @clinic) or profile link."
		}
	}

	if r.ContactEmail == "" && r.Webpage == "" && r.KakaoTalk == "" && r.WhatsApp == "" && r.Instagram == "" {
		errs["contact"] = "Add at least one way to reach you."
	}

	n := utf8.RuneCountInString(r.Message)
	switch {
	case n == 0:
		errs["message"] = "Add a message."
	case n < minBodyLength:
		errs["message"] = "Add a little more detail about the service."
	case n > maxBodyLength:
		errs["message"] = "Shorten the message."
	}

	if r.Logo != nil {
		if _, msg := r.Logo.Validate(); msg != "" {
			errs["logo"] = msg
		}
	}

	return errs
}

func isValidKakaoTalk(v string) bool {
	return webpagePattern.MatchString(v) || kakaoIDPattern.MatchString(v)
}

func isValidWhatsApp(v string) bool {
	if whatsAppURLPattern.MatchString(v) {
		return true
	}
	if !whatsAppPhonePattern.MatchString(v) {
		return false
	}
	digits := 0
	for _, r := range v {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return digits >= 7 && digits <= 15
}

func isValidInstagram(v string) bool {
	if m := instagramURLPattern.FindStringSubmatch(v); m != nil {
		return !strings.Contains(m[1], "..")
	}
	if instagramHandlePattern.MatchString(v) {
		return !strings.Contains(v, "..")
	}
	return false
}
