import { describe, expect, it } from "vitest";
import {
  DEFAULT_DESCRIPTION,
  SITE_ORIGIN,
  SITE_TITLE,
  applyPageMeta,
  buildCanonicalUrl,
  formatPageTitle,
  truncateDescription,
  type MetaDocument,
  type MetaElement,
} from "./usePageMeta";

type FakeElement = MetaElement & {
  tagName: string;
  attrs: Record<string, string>;
};

type FakeDocument = MetaDocument<FakeElement> & {
  elements: FakeElement[];
};

function createFakeDocument(
  initial: Array<{ tagName: string; attrs: Record<string, string> }> = [],
): FakeDocument {
  const elements: FakeElement[] = [];

  function makeElement(
    tagName: string,
    attrs: Record<string, string> = {},
  ): FakeElement {
    const el: FakeElement = {
      tagName: tagName.toLowerCase(),
      attrs: { ...attrs },
      getAttribute(name: string) {
        return name in el.attrs ? el.attrs[name] : null;
      },
      setAttribute(name: string, value: string) {
        el.attrs[name] = value;
      },
      remove() {
        const idx = elements.indexOf(el);
        if (idx >= 0) elements.splice(idx, 1);
      },
    };
    return el;
  }

  for (const item of initial) {
    elements.push(makeElement(item.tagName, item.attrs));
  }

  return {
    title: SITE_TITLE,
    elements,
    head: {
      querySelector(selector: string) {
        const match = selector.match(/^([a-z]+)\[([a-z]+)="([^"]+)"\]$/i);
        if (!match) return null;
        const [, tag, attr, value] = match;
        return (
          elements.find(
            (el) =>
              el.tagName === tag.toLowerCase() && el.attrs[attr] === value,
          ) ?? null
        );
      },
      appendChild(node: FakeElement) {
        elements.push(node);
        return node;
      },
    },
    createElement(tagName: string) {
      return makeElement(tagName);
    },
  };
}

describe("formatPageTitle", () => {
  it("formats page titles and falls back to SITE_TITLE", () => {
    expect(formatPageTitle("FAQ")).toBe(`FAQ | ${SITE_TITLE}`);
    expect(formatPageTitle("  Work  ")).toBe(`Work | ${SITE_TITLE}`);
    expect(formatPageTitle(undefined)).toBe(SITE_TITLE);
    expect(formatPageTitle("")).toBe(SITE_TITLE);
    expect(formatPageTitle("   ")).toBe(SITE_TITLE);
  });
});

describe("truncateDescription", () => {
  it("normalizes whitespace and truncates cleanly at a word boundary", () => {
    expect(truncateDescription("  Hello\n\n  world  ")).toBe("Hello world");
    expect(truncateDescription("Short text", 20)).toBe("Short text");
    expect(
      truncateDescription("English teaching role in Gangnam Seoul", 25),
    ).toBe("English teaching role in…");
    expect(truncateDescription("Superlongsinglewordwithoutspaces", 10)).toBe(
      "Superlong…",
    );
  });
});

describe("buildCanonicalUrl", () => {
  it("normalizes paths against SITE_ORIGIN", () => {
    expect(buildCanonicalUrl(undefined)).toBe(`${SITE_ORIGIN}/`);
    expect(buildCanonicalUrl("")).toBe(`${SITE_ORIGIN}/`);
    expect(buildCanonicalUrl("/")).toBe(`${SITE_ORIGIN}/`);
    expect(buildCanonicalUrl("faq")).toBe(`${SITE_ORIGIN}/faq`);
    expect(buildCanonicalUrl("/faq")).toBe(`${SITE_ORIGIN}/faq`);
    expect(buildCanonicalUrl("/work/123/")).toBe(`${SITE_ORIGIN}/work/123`);
  });
});

describe("applyPageMeta", () => {
  it("updates existing head tags in place without duplicates and restores defaults on cleanup", () => {
    const doc = createFakeDocument([
      {
        tagName: "meta",
        attrs: { name: "description", content: DEFAULT_DESCRIPTION },
      },
      { tagName: "meta", attrs: { property: "og:title", content: SITE_TITLE } },
      {
        tagName: "meta",
        attrs: { property: "og:description", content: DEFAULT_DESCRIPTION },
      },
      {
        tagName: "meta",
        attrs: { property: "og:url", content: `${SITE_ORIGIN}/` },
      },
      { tagName: "link", attrs: { rel: "canonical", href: `${SITE_ORIGIN}/` } },
    ]);

    const cleanup = applyPageMeta(doc, {
      title: "FAQ",
      description: "Answers about posting on Pyeonhee.",
      canonicalPath: "/faq",
    });

    expect(doc.elements).toHaveLength(5);
    expect(doc.title).toBe(`FAQ | ${SITE_TITLE}`);
    expect(
      doc.head
        .querySelector('meta[name="description"]')
        ?.getAttribute("content"),
    ).toBe("Answers about posting on Pyeonhee.");
    expect(
      doc.head
        .querySelector('meta[property="og:title"]')
        ?.getAttribute("content"),
    ).toBe(`FAQ | ${SITE_TITLE}`);
    expect(
      doc.head
        .querySelector('meta[property="og:description"]')
        ?.getAttribute("content"),
    ).toBe("Answers about posting on Pyeonhee.");
    expect(
      doc.head
        .querySelector('meta[property="og:url"]')
        ?.getAttribute("content"),
    ).toBe(`${SITE_ORIGIN}/faq`);
    expect(
      doc.head.querySelector('link[rel="canonical"]')?.getAttribute("href"),
    ).toBe(`${SITE_ORIGIN}/faq`);

    cleanup();

    expect(doc.elements).toHaveLength(5);
    expect(doc.title).toBe(SITE_TITLE);
    expect(
      doc.head
        .querySelector('meta[name="description"]')
        ?.getAttribute("content"),
    ).toBe(DEFAULT_DESCRIPTION);
    expect(
      doc.head.querySelector('link[rel="canonical"]')?.getAttribute("href"),
    ).toBe(`${SITE_ORIGIN}/`);
  });

  it("creates missing head tags when absent", () => {
    const doc = createFakeDocument();

    applyPageMeta(doc, {
      title: "Work",
      description: "English jobs in Korea.",
      canonicalPath: "/work",
    });

    expect(doc.elements).toHaveLength(5);
    expect(
      doc.head
        .querySelector('meta[name="description"]')
        ?.getAttribute("content"),
    ).toBe("English jobs in Korea.");
    expect(
      doc.head.querySelector('link[rel="canonical"]')?.getAttribute("href"),
    ).toBe(`${SITE_ORIGIN}/work`);
  });

  it("adds and removes robots meta tag on cleanup when none existed beforehand", () => {
    const doc = createFakeDocument();

    const cleanup = applyPageMeta(doc, {
      title: "Not Found",
      noIndex: true,
    });

    expect(
      doc.head.querySelector('meta[name="robots"]')?.getAttribute("content"),
    ).toBe("noindex, nofollow");

    cleanup();

    expect(doc.head.querySelector('meta[name="robots"]')).toBeNull();
  });

  it("preserves an existing static robots meta tag on cleanup", () => {
    const doc = createFakeDocument([
      {
        tagName: "meta",
        attrs: { name: "robots", content: "noindex, nofollow" },
      },
    ]);

    const cleanup = applyPageMeta(doc, {
      title: "Not Found",
      noIndex: true,
    });

    expect(
      doc.elements.filter((el) => el.attrs.name === "robots"),
    ).toHaveLength(1);

    cleanup();

    expect(
      doc.head.querySelector('meta[name="robots"]')?.getAttribute("content"),
    ).toBe("noindex, nofollow");
  });
});
