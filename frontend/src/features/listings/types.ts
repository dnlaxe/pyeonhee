import type { formRules } from "../../config";

type ForSaleTag = (typeof formRules.forSale.category.options)[number];
type ServiceTag = (typeof formRules.service.category.options)[number];

export type WorkItem = {
  id: string;
  title: string;
  location: string;
  description: string;
  tags: string[];
  logo?: string;
  email?: string;
  pinned: boolean;
  status: string;
  createdAt: string;
};

export type ForSaleItem = {
  id: string;
  title: string;
  location: string;
  description: string;
  images: string[];
  tags: ForSaleTag[];
  price: string;
  email?: string;
  pinned: boolean;
  createdAt: string;
};

export type ServiceItem = {
  id: string;
  company: string;
  location: string;
  address?: string;
  logo: string;
  blurb: string;
  contact?: string;
  webpage?: string;
  kakaoTalk?: string;
  whatsApp?: string;
  instagram?: string;
  tags: ServiceTag[];
  pinned: boolean;
  createdAt: string;
};

export type ListingsResponse = {
  work: WorkItem[];
  forSale: ForSaleItem[];
  services: ServiceItem[];
};

export type ListingKind = "work" | "for-sale" | "service";
export type FeedKindFilter = ListingKind | "";

export type FeedItem = {
  kind: ListingKind;
  id: string;
  title: string;
  description: string;
  thumbUrl?: string;
  tags: readonly string[];
  pinned: boolean;
  createdAt: string;
  href: string;
};

export const listingKindLabel: Record<ListingKind, string> = {
  work: "Work",
  "for-sale": "For Sale",
  service: "Service",
};
