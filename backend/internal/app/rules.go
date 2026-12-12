package app

import (
	"regexp"

	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

// Must match frontend/src/config.ts.
const (
	maxEmailLength        = 254
	minTitleLength        = 2
	maxTitleLength        = 120
	minLocationLength     = 2
	maxLocationLength     = 40
	maxAddressLength      = 200
	maxPriceLength        = 60
	maxWebpageLength      = 500
	maxKakaoTalkLength    = 300
	maxWhatsAppLength     = 200
	maxInstagramLength    = 200
	minBodyLength         = 40
	maxBodyLength         = 5000
	minShortMessageLength = 10
	maxShortMessageLength = 2000

	maxForSaleImages = 3
)

var (
	emailPattern              = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	webpagePattern            = regexp.MustCompile(`(?i)^https?://\S+$`)
	kakaoIDPattern            = regexp.MustCompile(`^@?[\p{L}\p{N}._-]{2,64}$`)
	kakaoSchemelessURLPattern = regexp.MustCompile(`(?i)^(?:(?:pf|open|qr|plus|kko)\.kakao\.com|kko\.to)/\S+$`)
	whatsAppPhonePattern      = regexp.MustCompile(`^\+?[\d\s\p{Zs}().\-\x{2013}\x{2014}\x{2212}]+$`)
	whatsAppCodePattern       = regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`)
	instagramHandlePattern    = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9._]{0,28}[A-Za-z0-9_])?$`)

	whatsAppHosts = []string{
		"wa.me",
		"www.wa.me",
		"api.whatsapp.com",
		"web.whatsapp.com",
		"whatsapp.com",
		"www.whatsapp.com",
		"chat.whatsapp.com",
	}

	instagramHosts = []string{
		"instagram.com",
		"www.instagram.com",
		"m.instagram.com",
		"instagr.am",
		"www.instagr.am",
	}

	emailOptions         = []store.EmailOption{store.EmailOptionHide, store.EmailOptionShow}
	workEmploymentTypes  = []string{"Full-Time", "Part-Time", "Contract / Camp", "Freelance / Gig", "Internship"}
	workTeachingAreas    = []string{"Hagwon", "Public School", "International & Private School", "University & College", "Adult & Corporate", "Online Teaching", "Tutoring & Test Prep", "Other"}
	workNonTeachingAreas = []string{"Tech, IT & Data", "Sales, Trade & Biz Dev", "Marketing & PR", "Translation & Localization", "Design & Creative", "Media, Modeling & Talent", "Hospitality & F&B", "Customer Service & Support", "Operations, Admin & Finance", "Other"}
	workKoreanLevels     = []string{"No Korean", "Basic (TOPIK 1–2)", "Conversational (TOPIK 3–4)", "Fluent (TOPIK 5–6)"}

	forSaleCategories = []string{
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

	serviceCategories = []string{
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
)
