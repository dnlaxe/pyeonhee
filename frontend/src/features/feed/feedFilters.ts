import { withLocationTag } from "../listings/tags";
import {
  listingKindLabel,
  type FeedItem,
  type FeedKindFilter,
  type ForSaleItem,
  type ServiceItem,
  type WorkItem,
} from "../listings/types";

const FEED_PATHS: ReadonlySet<string> = new Set([
  "/",
  "/work",
  "/for-sale",
  "/services",
]);

export function isFeedPath(pathname: string): boolean {
  return FEED_PATHS.has(pathname);
}

export function feedPathForKind(kind: FeedKindFilter): string {
  switch (kind) {
    case "work":
      return "/work";
    case "for-sale":
      return "/for-sale";
    case "service":
      return "/services";
    case "":
      return "/";
  }
}

export function buildFeedUrl(kind: FeedKindFilter, query = ""): string {
  const path = feedPathForKind(kind);
  if (query.length === 0) return path;
  const params = new URLSearchParams({ q: query });
  return `${path}?${params.toString()}`;
}

export function parseKindParam(value: string | null): FeedKindFilter {
  if (value === "work" || value === "for-sale" || value === "service") {
    return value;
  }
  return "";
}

export function toFeedItems(
  work: WorkItem[],
  forSale: ForSaleItem[],
  services: ServiceItem[],
): FeedItem[] {
  return [
    ...work.map((w): FeedItem => ({
      kind: "work",
      id: w.id,
      title: w.title,
      description: w.description,
      thumbUrl: w.logo,
      tags: withLocationTag(w.location, w.tags),
      pinned: w.pinned,
      createdAt: w.createdAt,
      href: `/work/${w.id}`,
    })),
    ...forSale.map((item): FeedItem => ({
      kind: "for-sale",
      id: item.id,
      title: item.title,
      description: item.description,
      thumbUrl: item.images[0],
      tags: withLocationTag(item.location, item.tags),
      pinned: item.pinned,
      createdAt: item.createdAt,
      href: `/for-sale/${item.id}`,
    })),
    ...services.map((service): FeedItem => ({
      kind: "service",
      id: service.id,
      title: service.company,
      description: service.blurb,
      thumbUrl: service.logo || undefined,
      tags: withLocationTag(service.location, service.tags),
      pinned: service.pinned,
      createdAt: service.createdAt,
      href: `/services/${service.id}`,
    })),
  ];
}

export function latestFirst(posts: readonly FeedItem[]): FeedItem[] {
  return [...posts].sort((a, b) => {
    if (a.pinned !== b.pinned) {
      return a.pinned ? -1 : 1;
    }
    return b.createdAt.localeCompare(a.createdAt);
  });
}

function matchesSearch(item: FeedItem, query: string): boolean {
  const tokens = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (tokens.length === 0) return true;

  const haystack = [
    item.title,
    item.description,
    listingKindLabel[item.kind],
    ...item.tags,
  ]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();

  return tokens.every((token) => haystack.includes(token));
}

export function filterFeedItems(
  items: readonly FeedItem[],
  filters: { kind: FeedKindFilter; q: string },
): FeedItem[] {
  return items.filter(
    (item) =>
      (filters.kind === "" || item.kind === filters.kind) &&
      matchesSearch(item, filters.q),
  );
}
