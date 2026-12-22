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
});
