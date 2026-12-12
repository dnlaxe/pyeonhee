package app

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (r *CreateServiceRequest) normalize() {
	r.Company = strings.TrimSpace(r.Company)
	r.Category = strings.TrimSpace(r.Category)
	r.Location = strings.TrimSpace(r.Location)
	r.Address = strings.TrimSpace(r.Address)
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

	if utf8.RuneCountInString(r.Address) > maxAddressLength {
		errs["address"] = "Shorten the address."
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
			errs["kakaoTalk"] = "Enter a KakaoTalk ID (like immikorea) or a KakaoTalk link."
		}
	}

	if r.WhatsApp != "" {
		if utf8.RuneCountInString(r.WhatsApp) > maxWhatsAppLength {
			errs["whatsApp"] = "Shorten the WhatsApp number or link."
		} else if !isValidWhatsApp(r.WhatsApp) {
			errs["whatsApp"] = "Enter a phone number (like +82-10-1234-5678) or a WhatsApp link."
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

func hasWhitespace(s string) bool {
	return strings.IndexFunc(s, unicode.IsSpace) >= 0
}

func parseHTTPURL(raw string) (*url.URL, bool) {
	if hasWhitespace(raw) {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, false
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return nil, false
	}
	return u, true
}

func parseKnownHostURL(raw string, hosts []string) (*url.URL, bool) {
	lower := strings.ToLower(raw)
	candidate := raw
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		matched := false
		for _, host := range hosts {
			if strings.HasPrefix(lower, host+"/") {
				matched = true
				break
			}
		}
		if !matched {
			return nil, false
		}
		candidate = "https://" + raw
	}
	u, ok := parseHTTPURL(candidate)
	if !ok || !slices.Contains(hosts, strings.ToLower(u.Host)) {
		return nil, false
	}
	return u, true
}

func pathSegments(p string) []string {
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func isValidKakaoTalk(v string) bool {
	if _, ok := parseHTTPURL(v); ok {
		return true
	}
	if kakaoSchemelessURLPattern.MatchString(v) {
		_, ok := parseHTTPURL("https://" + v)
		return ok
	}
	return kakaoIDPattern.MatchString(v)
}

func isValidWhatsAppPhone(v string) bool {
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

func isValidWhatsApp(v string) bool {
	if u, ok := parseKnownHostURL(v, whatsAppHosts); ok {
		host := strings.ToLower(u.Host)
		segments := pathSegments(u.Path)
		switch host {
		case "wa.me", "www.wa.me":
			if len(segments) == 1 {
				return isValidWhatsAppPhone(segments[0])
			}
			return len(segments) == 2 &&
				(segments[0] == "message" || segments[0] == "qr") &&
				whatsAppCodePattern.MatchString(segments[1])
		case "api.whatsapp.com", "web.whatsapp.com", "whatsapp.com", "www.whatsapp.com":
			return len(segments) == 1 &&
				strings.EqualFold(segments[0], "send") &&
				isValidWhatsAppPhone(strings.TrimSpace(u.Query().Get("phone")))
		case "chat.whatsapp.com":
			if len(segments) == 1 {
				return whatsAppCodePattern.MatchString(segments[0])
			}
			return len(segments) == 2 &&
				strings.EqualFold(segments[0], "invite") &&
				whatsAppCodePattern.MatchString(segments[1])
		}
		return false
	}
	return isValidWhatsAppPhone(v)
}

func isValidInstagram(v string) bool {
	if u, ok := parseKnownHostURL(v, instagramHosts); ok {
		segments := pathSegments(u.Path)
		if len(segments) != 1 {
			return false
		}
		handle := strings.TrimPrefix(segments[0], "@")
		return instagramHandlePattern.MatchString(handle) && !strings.Contains(handle, "..")
	}
	handle := strings.TrimPrefix(v, "@")
	return instagramHandlePattern.MatchString(handle) && !strings.Contains(handle, "..")
}
