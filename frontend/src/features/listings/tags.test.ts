import { describe, expect, it } from "vitest";
import { toFeedItems } from "../feed/feedFilters";
import { withLocationTag } from "./tags";

describe("withLocationTag", () => {
  it("prepends location as the first tag", () => {
    expect(
      withLocationTag("Gangnam, Seoul", ["Full-Time", "Teaching"]),
    ).toEqual(["Gangnam, Seoul", "Full-Time", "Teaching"]);
  });

  it("trims surrounding whitespace on location", () => {
    expect(withLocationTag("  Busan  ", ["Dental"])).toEqual([
      "Busan",
      "Dental",
    ]);
  });

  it("skips empty or undefined location", () => {
    expect(withLocationTag("", ["Furniture"])).toEqual(["Furniture"]);
    expect(withLocationTag("   ", ["Furniture"])).toEqual(["Furniture"]);
    expect(withLocationTag(undefined, ["Furniture"])).toEqual(["Furniture"]);
  });

  it("deduplicates if location already exists in tags", () => {
    expect(withLocationTag("Seoul", ["Dental", "Seoul"])).toEqual([
      "Seoul",
      "Dental",
    ]);
  });

  it('omits "No Korean" from displayed tags', () => {
    expect(
      withLocationTag("Gangnam, Seoul", [
        "Full-Time",
        "Teaching",
        "Hagwon",
        "No Korean",
      ]),
    ).toEqual(["Gangnam, Seoul", "Full-Time", "Teaching", "Hagwon"]);

    expect(
      withLocationTag("Gangnam, Seoul", ["Full-Time", "Basic (TOPIK 1–2)"]),
    ).toEqual(["Gangnam, Seoul", "Full-Time", "Basic (TOPIK 1–2)"]);
  });
});

describe("toFeedItems location tags", () => {
  it("puts location first in tags for work, for-sale, and service items", () => {
    const items = toFeedItems(
      [
        {
          id: "w1",
          title: "Teacher",
          location: "Gangnam, Seoul",
          description: "Desc",
          tags: ["Full-Time", "Teaching"],
          pinned: false,
          status: "published",
          createdAt: "2026-01-01T00:00:00Z",
        },
      ],
      [
        {
          id: "f1",
          title: "Desk",
          location: "Seongsu, Seoul",
          description: "Desc",
          images: [],
          tags: ["Furniture"],
          price: "₩50,000",
          pinned: false,
          createdAt: "2026-01-01T00:00:00Z",
        },
      ],
      [
        {
          id: "s1",
          company: "Clinic",
          location: "Itaewon, Seoul",
          logo: "",
          blurb: "Desc",
          tags: ["Dental"],
          pinned: false,
          createdAt: "2026-01-01T00:00:00Z",
        },
      ],
    );

    expect(items.map((i) => i.tags)).toEqual([
      ["Gangnam, Seoul", "Full-Time", "Teaching"],
      ["Seongsu, Seoul", "Furniture"],
      ["Itaewon, Seoul", "Dental"],
    ]);
  });
});
