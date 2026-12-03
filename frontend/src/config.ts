export const config = {
  postKinds: ["job", "market", "service"],
  feed: {
    initialCount: 20,
    batchSize: 20,
  },
} as const;

// Must match backend/internal/app/rules.go.
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const WEBPAGE_PATTERN = /^https?:\/\/\S+$/i;
const KAKAO_ID_PATTERN = /^@?[\p{L}\p{N}._-]{2,64}$/u;
const WHATSAPP_URL_PATTERN =
  /^https?:\/\/(?:www\.)?wa\.me\/\+?\d{7,15}(?:\/|\?\S*)?$/i;
const WHATSAPP_PHONE_PATTERN = /^\+?[\d\s().-]+$/;
const INSTAGRAM_HANDLE_PATTERN =
  /^@?[A-Za-z0-9_](?:[A-Za-z0-9._]{0,28}[A-Za-z0-9_])?$/;
const INSTAGRAM_URL_PATTERN =
  /^https?:\/\/(?:www\.|m\.)?instagram\.com\/([A-Za-z0-9_](?:[A-Za-z0-9._]{0,28}[A-Za-z0-9_])?)\/?(?:\?\S*)?$/i;
const ALLOWED_PHOTO_TYPES = ["image/jpeg", "image/png", "image/webp"] as const;
const MAX_PHOTO_BYTES = 2 * 1024 * 1024;

const EMAIL_RULE = { maxLength: 254, pattern: EMAIL_PATTERN } as const;
const TITLE_RULE = { minLength: 2, maxLength: 120 } as const;
const LOCATION_RULE = { minLength: 2, maxLength: 100 } as const;
const BODY_RULE = { minLength: 40, maxLength: 5000 } as const;
const SHORT_MESSAGE_RULE = { minLength: 10, maxLength: 2000 } as const;

export const formRules = {
  jobs: {
    copy: {
      label: "Job",
      title: "Post a job",
      privacy:
        "Your job post may appear on the job board for foreigners living in Korea. Include only details you are comfortable sharing publicly. pyeonhee does not sell your information or use it for ads.",
    },
    email: EMAIL_RULE,
    emailOption: {
      options: [
        {
          value: "hide",
          label: "Hide email. Your email address won't be shown in the post.",
        },
        {
          value: "show",
          label: "Show email. The post will show your email address.",
        },
      ],
    },
    title: TITLE_RULE,
    photos: {
      max: 1,
      maxBytes: MAX_PHOTO_BYTES,
      allowedTypes: ALLOWED_PHOTO_TYPES,
    },
    location: LOCATION_RULE,
    employmentType: {
      options: [
        "Full-Time",
        "Part-Time",
        "Contract / Camp",
        "Freelance / Gig",
        "Internship",
      ] as readonly string[],
    },
    track: {
      options: {
        Teaching: [
          "Hagwon",
          "Public School",
          "International & Private School",
          "University & College",
          "Adult & Corporate",
          "Online Teaching",
          "Tutoring & Test Prep",
          "Other",
        ],
        "Non-teaching": [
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
        ],
      } as Record<string, readonly string[]>,
    },
    korean: {
      options: [
        "No Korean",
        "Basic (TOPIK 1–2)",
        "Conversational (TOPIK 3–4)",
        "Fluent (TOPIK 5–6)",
      ] as readonly string[],
    },
    description: BODY_RULE,
  },
  market: {
    copy: {
      label: "Market",
      title: "Post to market",
      privacy:
        "Your listing may appear on the market for foreigners living in Korea. Include only details you are comfortable sharing publicly. pyeonhee does not sell your information or use it for ads.",
    },
    email: EMAIL_RULE,
    emailOption: {
      options: [
        {
          value: "hide",
          label: "Hide email. Your email address won't be shown in the post.",
        },
        {
          value: "show",
          label: "Show email. The post will show your email address.",
        },
      ],
    },
    title: TITLE_RULE,
    photos: {
      max: 3,
      maxBytes: MAX_PHOTO_BYTES,
      allowedTypes: ALLOWED_PHOTO_TYPES,
    },
    location: LOCATION_RULE,
    listingType: {
      options: ["Selling", "Wanted", "Free"] as readonly string[],
    },
    category: {
      options: [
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
      ] as readonly string[],
    },
    price: { maxLength: 60 },
    description: BODY_RULE,
    descriptionPlaceholders: {
      Furniture:
        "Include rough dimensions (cm), whether it disassembles, elevator access, and your move-out date.",
      Appliances:
        "Mention voltage (220V vs. 110V), plug type, purchase year, and whether pickup needs a car.",
      Electronics:
        "Include model, keyboard layout (US vs. KR), specs, and battery or screen condition.",
      "Home & Kitchen":
        "Mention condition, quantity or set pieces, and pickup or parcel options.",
      "Clothing & Accessories":
        "Include US/EU/KR size (e.g. US 9 / 270mm), brand, condition, and parcel options.",
      "Bikes & Vehicles":
        "Include frame size or model year, mileage/condition, accessories, and where to meet.",
      "Sports & Outdoors":
        "Include size/specs, condition, how often it was used, and pickup details.",
      "Books, Music & Hobbies":
        "Include edition/language or model, condition, and pickup or parcel options.",
      "Baby & Kids":
        "Include age range, brand/model, condition, and pickup details.",
      Other:
        "Include condition, what's included, and your pickup or delivery details.",
    } as Record<string, string>,
  },
  service: {
    copy: {
      label: "Service",
      title: "Post a service",
      privacy:
        "Your service may appear on English Services for foreigners living in Korea. Include only details you are comfortable sharing publicly. pyeonhee does not sell your information or use it for ads.",
    },
    company: TITLE_RULE,
    category: {
      options: [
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
      ] as readonly string[],
    },
    location: LOCATION_RULE,
    email: EMAIL_RULE,
    webpage: {
      maxLength: 500,
      pattern: WEBPAGE_PATTERN,
    },
    kakaoTalk: {
      maxLength: 300,
      urlPattern: WEBPAGE_PATTERN,
      idPattern: KAKAO_ID_PATTERN,
    },
    whatsApp: {
      maxLength: 200,
      urlPattern: WHATSAPP_URL_PATTERN,
      phonePattern: WHATSAPP_PHONE_PATTERN,
      minDigits: 7,
      maxDigits: 15,
    },
    instagram: {
      maxLength: 200,
      handlePattern: INSTAGRAM_HANDLE_PATTERN,
      urlPattern: INSTAGRAM_URL_PATTERN,
    },
    message: BODY_RULE,
    photos: {
      max: 1,
      maxBytes: MAX_PHOTO_BYTES,
      allowedTypes: ALLOWED_PHOTO_TYPES,
    },
  },
  contact: {
    email: EMAIL_RULE,
    message: SHORT_MESSAGE_RULE,
  },
  report: {
    email: EMAIL_RULE,
    message: SHORT_MESSAGE_RULE,
  },
  payment: {
    // Must match backend/internal/app/checkout_handlers.go.
    pinFeeKRW: 5000,
    pinFeeLabel: "₩5,000",
    options: [{ value: "mock", label: "Mock" }],
  },
} as const;

export const postCopy = {
  job: formRules.jobs.copy,
  market: formRules.market.copy,
  service: formRules.service.copy,
} as const;

export type NavLink = {
  path: string;
  label: string;
  accent?: boolean;
};

export const navLinks: NavLink[] = [
  { path: "/", label: "Latest posts" },
  { path: "/?kind=job", label: "Work", accent: true },
  { path: "/?kind=market", label: "For Sale", accent: true },
  { path: "/?kind=service", label: "Services", accent: true },
  { path: "/post", label: "Post" },
  { path: "/faq", label: "FAQ" },
];

export type FooterLink = {
  to: string;
  label: string;
};

export const footerLinks: FooterLink[] = [
  { to: "/", label: "Latest posts" },
  { to: "/post", label: "Post" },
  { to: "/faq", label: "FAQ" },
];

export const heroPhrases: readonly [string, string][] = [
  ["Parting with", "used items"],
  ["Seeking", "English services"],
  ["Pondering", "your next role"],
  ["Scouting for", "your team"],
  ["Perusing", "secondhand finds"],
  ["Serving", "English speakers"],
  ["Rehoming", "free furniture"],
  ["Recruiting", "teaching talent"],
];

export const suggestedSearches: readonly string[] = [
  "hagwon",
  "seongsu",
  "furniture",
  "visa",
  "free",
  "bike",
  "monitor",
  "housing",
  "moving",
  "part-time",
  "itaewon",
  "gangnam",
  "electronics",
];
