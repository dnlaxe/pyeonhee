package app

import "regexp"

// Must match frontend/src/config.ts.
const (
	maxEmailLength        = 254
	minTitleLength        = 2
	maxTitleLength        = 120
	minLocationLength     = 2
	maxLocationLength     = 100
	maxPriceLength        = 60
	maxWebpageLength      = 500
	maxKakaoTalkLength    = 300
	maxWhatsAppLength     = 200
	maxInstagramLength    = 200
	minBodyLength         = 40
	maxBodyLength         = 5000
	minShortMessageLength = 10
	maxShortMessageLength = 2000

	maxPhotoBytes   = 2 << 20
	maxMarketImages = 3
)

var (
	emailPattern           = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	webpagePattern         = regexp.MustCompile(`(?i)^https?://\S+$`)
	kakaoIDPattern         = regexp.MustCompile(`^@?[\p{L}\p{N}._-]{2,64}$`)
	whatsAppURLPattern     = regexp.MustCompile(`(?i)^https?://(?:www\.)?wa\.me/\+?\d{7,15}(?:/|\?\S*)?$`)
	whatsAppPhonePattern   = regexp.MustCompile(`^\+?[\d\s().-]+$`)
	instagramHandlePattern = regexp.MustCompile(`^@?[A-Za-z0-9_](?:[A-Za-z0-9._]{0,28}[A-Za-z0-9_])?$`)
	instagramURLPattern    = regexp.MustCompile(`(?i)^https?://(?:www\.|m\.)?instagram\.com/([A-Za-z0-9_](?:[A-Za-z0-9._]{0,28}[A-Za-z0-9_])?)/?(?:\?\S*)?$`)

	photoExt = map[string]string{
		"image/jpeg": "jpg",
		"image/png":  "png",
		"image/webp": "webp",
	}

	emailOptions        = []string{"hide", "show"}
	jobEmploymentTypes  = []string{"Full-Time", "Part-Time", "Contract / Camp", "Freelance / Gig", "Internship"}
	jobTeachingAreas    = []string{"Hagwon", "Public School", "International & Private School", "University & College", "Adult & Corporate", "Online Teaching", "Tutoring & Test Prep", "Other"}
	jobNonTeachingAreas = []string{"Tech, IT & Data", "Sales, Trade & Biz Dev", "Marketing & PR", "Translation & Localization", "Design & Creative", "Media, Modeling & Talent", "Hospitality & F&B", "Customer Service & Support", "Operations, Admin & Finance", "Other"}
	jobKoreanLevels     = []string{"No Korean", "Basic (TOPIK 1–2)", "Conversational (TOPIK 3–4)", "Fluent (TOPIK 5–6)"}

	marketCategories = []string{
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
