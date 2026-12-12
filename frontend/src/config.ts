export const config = {
  postKinds: ["work", "for-sale", "service"],
  feed: {
    initialCount: 20,
    batchSize: 20,
  },
} as const;

// Must match backend/internal/app/rules.go.
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const WEBPAGE_PATTERN = /^https?:\/\/\S+$/i;
const KAKAO_ID_PATTERN = /^@?[\p{L}\p{N}._-]{2,64}$/u;
const KAKAO_SCHEMELESS_URL_PATTERN =
  /^(?:(?:pf|open|qr|plus|kko)\.kakao\.com|kko\.to)\/\S+$/i;
const WHATSAPP_PHONE_PATTERN =
  /^\+?[\d\s\p{Zs}().\-\u2013\u2014\u2212]+$/u;
const WHATSAPP_CODE_PATTERN = /^[A-Za-z0-9_-]{6,64}$/;
const INSTAGRAM_HANDLE_PATTERN =
  /^[A-Za-z0-9_](?:[A-Za-z0-9._]{0,28}[A-Za-z0-9_])?$/;
const WHATSAPP_HOSTS: ReadonlySet<string> = new Set([
  "wa.me",
  "www.wa.me",
  "api.whatsapp.com",
  "web.whatsapp.com",
  "whatsapp.com",
  "www.whatsapp.com",
  "chat.whatsapp.com",
]);
const INSTAGRAM_HOSTS: ReadonlySet<string> = new Set([
  "instagram.com",
  "www.instagram.com",
  "m.instagram.com",
  "instagr.am",
  "www.instagr.am",
]);
const ALLOWED_PHOTO_TYPES = ["image/jpeg", "image/png", "image/webp"] as const;
const MAX_PHOTO_BYTES = 2 * 1024 * 1024;

const EMAIL_RULE = { maxLength: 254, pattern: EMAIL_PATTERN } as const;
const TITLE_RULE = { minLength: 2, maxLength: 120 } as const;
const LOCATION_RULE = { minLength: 2, maxLength: 40 } as const;
const BODY_RULE = { minLength: 40, maxLength: 5000 } as const;
const SHORT_MESSAGE_RULE = { minLength: 10, maxLength: 2000 } as const;
const LISTING_EMAIL_HINTS = {
  withPins:
    "Used for your publish confirmation, manage link, and payment receipt if pinned. Replies go here too.",
  freeOnly:
    "Used for your publish confirmation and manage link. Replies go here too.",
} as const;

export const formRules = {
  work: {
    copy: {
      label: "Work",
      title: "Post work",
      durationLabel: "2 months",
      privacy:
        "Your work post may appear on Pyeonhee for foreigners living in Korea. Include only details you are comfortable sharing publicly. pyeonhee does not sell your information or use it for ads.",
      hints: {
        email: LISTING_EMAIL_HINTS,
        location: "Short area or city. Shown as the first tag.",
      },
      placeholders: {
        location: "e.g. Gangnam, Seoul or Remote",
      },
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
  forSale: {
    copy: {
      label: "For Sale",
      title: "Post an item for sale",
      durationLabel: "2 weeks",
      privacy:
        "Your listing may appear on For Sale for foreigners living in Korea. Include only details you are comfortable sharing publicly. pyeonhee does not sell your information or use it for ads.",
      hints: {
        email: LISTING_EMAIL_HINTS,
        location: "Neighborhood or city for pickup. Shown as the first tag.",
      },
      placeholders: {
        location: "e.g. Seongsu, Seoul",
      },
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
  },
  service: {
    copy: {
      label: "Service",
      title: "Post a service",
      durationLabel: "6 months",
      privacy:
        "Your service may appear on English Services for foreigners living in Korea. Include only details you are comfortable sharing publicly. pyeonhee does not sell your information or use it for ads.",
      hints: {
        email: {
          withPins:
            "Used only for your publish confirmation (and payment receipt if pinned). Not shown publicly.",
          freeOnly:
            "Used only for your publish confirmation. Not shown publicly.",
        },
        location: "Short area or city. Shown as the first tag.",
        address: "Optional. Street address if customers visit in person.",
      },
      placeholders: {
        location: "e.g. Itaewon, Seoul or Online",
        address: "e.g. 123 Itaewon-ro, Yongsan-gu, Seoul",
      },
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
    address: { maxLength: 200 },
    email: EMAIL_RULE,
    webpage: {
      maxLength: 500,
      pattern: WEBPAGE_PATTERN,
    },
    kakaoTalk: {
      maxLength: 300,
      schemelessUrlPattern: KAKAO_SCHEMELESS_URL_PATTERN,
      idPattern: KAKAO_ID_PATTERN,
    },
    whatsApp: {
      maxLength: 200,
      phonePattern: WHATSAPP_PHONE_PATTERN,
      codePattern: WHATSAPP_CODE_PATTERN,
      hosts: WHATSAPP_HOSTS,
      minDigits: 7,
      maxDigits: 15,
    },
    instagram: {
      maxLength: 200,
      handlePattern: INSTAGRAM_HANDLE_PATTERN,
      hosts: INSTAGRAM_HOSTS,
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
    // Must match backend/internal/app/payment_handlers.go.
    pinsEnabled: import.meta.env.VITE_PINS_ENABLED === "true",
    pinFeeKRW: 5000,
    pinFeeLabel: "₩5,000",
    options: [{ value: "mock", label: "Mock" }],
  },
} as const;

export const postCopy = {
  work: formRules.work.copy,
  "for-sale": formRules.forSale.copy,
  service: formRules.service.copy,
} as const;

export type NavLink = {
  path: string;
  label: string;
  accent?: boolean;
};

export const navLinks: NavLink[] = [
  { path: "/", label: "Latest posts" },
  { path: "/?kind=work", label: "Work", accent: true },
  { path: "/?kind=for-sale", label: "For Sale", accent: true },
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
