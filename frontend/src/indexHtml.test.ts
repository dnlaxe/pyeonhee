import { describe, expect, it } from "vitest";
import indexHtml from "../index.html?raw";

describe("index.html pre-launch SEO guard", () => {
  it("includes a robots meta tag with noindex and nofollow", () => {
    const match = indexHtml.match(
      /<meta\s+name="robots"\s+content="([^"]+)"\s*\/?>/i,
    );
    expect(match).not.toBeNull();

    const directives = (match?.[1] ?? "")
      .split(",")
      .map((d) => d.trim().toLowerCase());
    expect(directives).toContain("noindex");
    expect(directives).toContain("nofollow");
  });

  it("includes default description, canonical link, and base Open Graph tags", () => {
    expect(indexHtml).toMatch(
      /<meta\s+name="description"\s+content="[^"]+"\s*\/?>/i,
    );
    expect(indexHtml).toMatch(
      /<link\s+rel="canonical"\s+href="https:\/\/pyeonhee\.com\/"\s*\/?>/i,
    );
    expect(indexHtml).toMatch(
      /<meta\s+property="og:site_name"\s+content="Pyeonhee"\s*\/?>/i,
    );
    expect(indexHtml).toMatch(
      /<meta\s+property="og:type"\s+content="website"\s*\/?>/i,
    );
    expect(indexHtml).toMatch(
      /<meta\s+property="og:title"\s+content="Pyeonhee"\s*\/?>/i,
    );
    expect(indexHtml).toMatch(
      /<meta\s+property="og:description"\s+content="[^"]+"\s*\/?>/i,
    );
    expect(indexHtml).toMatch(
      /<meta\s+property="og:url"\s+content="https:\/\/pyeonhee\.com\/"\s*\/?>/i,
    );
  });
});
