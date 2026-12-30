import { useEffect } from "react";

export const SITE_TITLE = "Pyeonhee";
export const SITE_ORIGIN = "https://pyeonhee.com";
export const DEFAULT_DESCRIPTION =
  "Jobs, secondhand items, and English-friendly services for foreigners living in Korea.";

const DEFAULT_MAX_DESCRIPTION_LENGTH = 160;

export type PageMeta = {
  title?: string;
  description?: string;
  canonicalPath?: string;
  noIndex?: boolean;
};

export type MetaElement = {
  getAttribute(name: string): string | null;
  setAttribute(name: string, value: string): void;
  remove(): void;
};

export type MetaDocument<E extends MetaElement = MetaElement> = {
  title: string;
  head: {
    querySelector(selector: string): E | null;
    appendChild(node: E): unknown;
  };
  createElement(tagName: string): E;
};

export function formatPageTitle(title?: string): string {
  const trimmed = title?.trim();
  return trimmed ? `${trimmed} | ${SITE_TITLE}` : SITE_TITLE;
}

export function truncateDescription(
  text: string,
  maxLength: number = DEFAULT_MAX_DESCRIPTION_LENGTH,
): string {
  const normalized = text.replace(/\s+/g, " ").trim();
  if (normalized.length <= maxLength) return normalized;
  const budget = Math.max(1, maxLength - 1);
  const window = normalized.slice(0, budget + 1);
  const lastSpace = window.lastIndexOf(" ");
  const cut =
    lastSpace > 0 ? window.slice(0, lastSpace) : normalized.slice(0, budget);
  return `${cut}…`;
}

export function buildCanonicalUrl(canonicalPath?: string): string {
  const trimmed = canonicalPath?.trim() ?? "";
  if (!trimmed || trimmed === "/") return `${SITE_ORIGIN}/`;
  const withLeading = trimmed.startsWith("/") ? trimmed : `/${trimmed}`;
  const normalized = withLeading.replace(/\/+$/, "") || "/";
  return `${SITE_ORIGIN}${normalized}`;
}

function upsertHeadTag<E extends MetaElement>(
  doc: MetaDocument<E>,
  tagName: "meta" | "link",
  keyAttr: "name" | "property" | "rel",
  keyValue: string,
  valueAttr: "content" | "href",
  value: string,
): E {
  let el = doc.head.querySelector(`${tagName}[${keyAttr}="${keyValue}"]`);
  if (!el) {
    el = doc.createElement(tagName);
    el.setAttribute(keyAttr, keyValue);
    doc.head.appendChild(el);
  }
  el.setAttribute(valueAttr, value);
  return el;
}

export function applyPageMeta<E extends MetaElement>(
  doc: MetaDocument<E>,
  meta: PageMeta,
): () => void {
  const title = formatPageTitle(meta.title);
  const description = meta.description?.trim()
    ? truncateDescription(meta.description)
    : DEFAULT_DESCRIPTION;
  const canonicalUrl = buildCanonicalUrl(meta.canonicalPath);

  doc.title = title;
  upsertHeadTag(doc, "meta", "name", "description", "content", description);
  upsertHeadTag(doc, "meta", "property", "og:title", "content", title);
  upsertHeadTag(
    doc,
    "meta",
    "property",
    "og:description",
    "content",
    description,
  );
  upsertHeadTag(doc, "meta", "property", "og:url", "content", canonicalUrl);
  upsertHeadTag(doc, "link", "rel", "canonical", "href", canonicalUrl);

  let robotsCleanup: (() => void) | undefined;
  if (meta.noIndex) {
    const existing = doc.head.querySelector('meta[name="robots"]');
    const previousContent = existing?.getAttribute("content") ?? null;
    const el = upsertHeadTag(
      doc,
      "meta",
      "name",
      "robots",
      "content",
      "noindex, nofollow",
    );
    robotsCleanup = () => {
      if (previousContent !== null) {
        el.setAttribute("content", previousContent);
      } else {
        el.remove();
      }
    };
  }

  return () => {
    doc.title = SITE_TITLE;
    upsertHeadTag(
      doc,
      "meta",
      "name",
      "description",
      "content",
      DEFAULT_DESCRIPTION,
    );
    upsertHeadTag(doc, "meta", "property", "og:title", "content", SITE_TITLE);
    upsertHeadTag(
      doc,
      "meta",
      "property",
      "og:description",
      "content",
      DEFAULT_DESCRIPTION,
    );
    upsertHeadTag(
      doc,
      "meta",
      "property",
      "og:url",
      "content",
      `${SITE_ORIGIN}/`,
    );
    upsertHeadTag(doc, "link", "rel", "canonical", "href", `${SITE_ORIGIN}/`);
    robotsCleanup?.();
  };
}

export function usePageMeta({
  title,
  description,
  canonicalPath,
  noIndex,
}: PageMeta): void {
  useEffect(
    () =>
      applyPageMeta<Element>(document, {
        title,
        description,
        canonicalPath,
        noIndex,
      }),
    [title, description, canonicalPath, noIndex],
  );
}
