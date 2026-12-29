import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { LoadingStatus } from "./LoadingStatus";

describe("LoadingStatus", () => {
  it("renders a live status region with an indeterminate spinner and label", () => {
    const html = renderToStaticMarkup(
      <LoadingStatus label="Checking for spam and publishing…" />,
    );
    expect(html).toContain('role="status"');
    expect(html).toContain('aria-live="polite"');
    expect(html).toContain("<progress");
    expect(html).toContain("loading-spinner");
    expect(html).toContain('aria-hidden="true"');
    expect(html).not.toContain("value=");
    expect(html).toContain("Checking for spam and publishing…");
  });

  it("merges optional extraClass onto the container", () => {
    const html = renderToStaticMarkup(
      <LoadingStatus label="Checking for spam…" extraClass="pt-6" />,
    );
    expect(html).toContain("flex items-center gap-2.5 pt-6");
  });
});
