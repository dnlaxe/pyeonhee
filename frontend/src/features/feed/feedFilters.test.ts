import { describe, expect, it } from "vitest";
import { buildFeedUrl, feedPathForKind, isFeedPath } from "./feedFilters";

describe("isFeedPath", () => {
  it("matches the root and dedicated category paths only", () => {
    expect(isFeedPath("/")).toBe(true);
    expect(isFeedPath("/work")).toBe(true);
    expect(isFeedPath("/for-sale")).toBe(true);
    expect(isFeedPath("/services")).toBe(true);

    expect(isFeedPath("/work/123")).toBe(false);
    expect(isFeedPath("/faq")).toBe(false);
    expect(isFeedPath("/post")).toBe(false);
    expect(isFeedPath("/work/")).toBe(false);
  });
});

describe("feedPathForKind", () => {
  it("maps each feed kind filter to its canonical route", () => {
    expect(feedPathForKind("")).toBe("/");
    expect(feedPathForKind("work")).toBe("/work");
    expect(feedPathForKind("for-sale")).toBe("/for-sale");
    expect(feedPathForKind("service")).toBe("/services");
  });
});

describe("buildFeedUrl", () => {
  it("combines canonical category paths with optional search query", () => {
    expect(buildFeedUrl("")).toBe("/");
    expect(buildFeedUrl("work")).toBe("/work");
    expect(buildFeedUrl("for-sale", "")).toBe("/for-sale");
    expect(buildFeedUrl("service", "dental")).toBe("/services?q=dental");
    expect(buildFeedUrl("work", "english teacher")).toBe(
      "/work?q=english+teacher",
    );
    expect(buildFeedUrl("", "seongsu")).toBe("/?q=seongsu");
  });
});
