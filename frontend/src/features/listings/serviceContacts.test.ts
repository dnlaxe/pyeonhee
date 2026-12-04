import { describe, expect, it } from "vitest";
import {
  formatInstagram,
  formatKakaoTalk,
  formatWhatsApp,
  safeHttpUrl,
} from "./serviceContacts";

describe("safeHttpUrl", () => {
  it("accepts valid http and https URLs and trims surrounding whitespace", () => {
    expect(safeHttpUrl("  https://example.com/path?a=1  ")).toBe(
      "https://example.com/path?a=1",
    );
    expect(safeHttpUrl("http://example.com")).toBe("http://example.com");
  });

  it("returns null for undefined, empty, or whitespace-only input", () => {
    expect(safeHttpUrl(undefined)).toBeNull();
    expect(safeHttpUrl("")).toBeNull();
    expect(safeHttpUrl("   ")).toBeNull();
  });

  it("returns null for URLs containing internal whitespace", () => {
    expect(safeHttpUrl("https://example.com/a b")).toBeNull();
  });

  it("rejects non-HTTP(S) schemes", () => {
    expect(safeHttpUrl("javascript:alert(1)")).toBeNull();
    expect(safeHttpUrl("mailto:test@example.com")).toBeNull();
    expect(safeHttpUrl("data:text/html,hi")).toBeNull();
    expect(safeHttpUrl("ftp://example.com")).toBeNull();
  });

  it("returns null for bare domains or malformed URLs", () => {
    expect(safeHttpUrl("example.com")).toBeNull();
    expect(safeHttpUrl("https://")).toBeNull();
  });
});

describe("formatKakaoTalk", () => {
  it("returns null for undefined, empty, or whitespace-only input", () => {
    expect(formatKakaoTalk(undefined)).toBeNull();
    expect(formatKakaoTalk("")).toBeNull();
    expect(formatKakaoTalk("   ")).toBeNull();
  });

  it("formats valid http(s) links regardless of protocol casing", () => {
    expect(formatKakaoTalk("  https://open.kakao.com/o/abc123  ")).toEqual({
      kind: "link",
      href: "https://open.kakao.com/o/abc123",
      label: "https://open.kakao.com/o/abc123",
    });
    expect(formatKakaoTalk("HTTPS://open.kakao.com/o/abc123")).toEqual({
      kind: "link",
      href: "HTTPS://open.kakao.com/o/abc123",
      label: "HTTPS://open.kakao.com/o/abc123",
    });
  });

  it("returns null for malformed http(s) values", () => {
    expect(formatKakaoTalk("https://open.kakao.com/o/a b")).toBeNull();
    expect(formatKakaoTalk("https://")).toBeNull();
  });

  it("formats plain IDs with surrounding whitespace trimmed", () => {
    expect(formatKakaoTalk("  immikorea  ")).toEqual({
      kind: "id",
      value: "immikorea",
    });
  });
});

describe("formatWhatsApp", () => {
  it("returns null for undefined, empty, or whitespace-only input", () => {
    expect(formatWhatsApp(undefined)).toBeNull();
    expect(formatWhatsApp("")).toBeNull();
    expect(formatWhatsApp("   ")).toBeNull();
  });

  it("formats phone numbers with punctuation into wa.me links", () => {
    expect(formatWhatsApp("  +82-10-1234-5678  ")).toEqual({
      href: "https://wa.me/821012345678",
      label: "+82-10-1234-5678",
    });
  });

  it("enforces the 7 to 15 digit boundary for phone numbers", () => {
    expect(formatWhatsApp("1234567")).toEqual({
      href: "https://wa.me/1234567",
      label: "1234567",
    });
    expect(formatWhatsApp("123456789012345")).toEqual({
      href: "https://wa.me/123456789012345",
      label: "123456789012345",
    });
    expect(formatWhatsApp("123456")).toBeNull();
    expect(formatWhatsApp("1234567890123456")).toBeNull();
  });

  it("formats wa.me and www.wa.me URLs into normalized links", () => {
    expect(formatWhatsApp("https://wa.me/821012345678")).toEqual({
      href: "https://wa.me/821012345678",
      label: "+821012345678",
    });
    expect(
      formatWhatsApp("https://www.wa.me/+821012345678/?text=hello"),
    ).toEqual({
      href: "https://wa.me/821012345678",
      label: "+821012345678",
    });
  });

  it("rejects wa.me URLs outside the 7 to 15 digit boundary", () => {
    expect(formatWhatsApp("https://wa.me/123456")).toBeNull();
    expect(formatWhatsApp("https://wa.me/1234567890123456")).toBeNull();
  });

  it("rejects URLs on non-wa.me hosts", () => {
    expect(formatWhatsApp("https://example.com/821012345678")).toBeNull();
    expect(formatWhatsApp("https://evilwa.me/821012345678")).toBeNull();
  });
});

describe("formatInstagram", () => {
  it("returns null for undefined, empty, or whitespace-only input", () => {
    expect(formatInstagram(undefined)).toBeNull();
    expect(formatInstagram("")).toBeNull();
    expect(formatInstagram("   ")).toBeNull();
  });

  it("formats bare and @-prefixed handles", () => {
    expect(formatInstagram("  clinic_seoul  ")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
    expect(formatInstagram(" @clinic.seoul ")).toEqual({
      href: "https://instagram.com/clinic.seoul",
      label: "@clinic.seoul",
    });
  });

  it("formats profile URLs on instagram.com, www, and m subdomains", () => {
    expect(formatInstagram("https://instagram.com/clinic_seoul")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
    expect(
      formatInstagram("https://www.instagram.com/clinic_seoul/?hl=en"),
    ).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
    expect(formatInstagram("https://m.instagram.com/@clinic_seoul/")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
  });

  it("rejects non-Instagram hosts and non-profile paths", () => {
    expect(formatInstagram("https://evil.com/clinic_seoul")).toBeNull();
    expect(formatInstagram("https://instagram.com/")).toBeNull();
    expect(formatInstagram("https://instagram.com/p/abc123")).toBeNull();
  });

  it("rejects invalid handle formats and lengths", () => {
    const maxHandle = "a".repeat(30);
    expect(formatInstagram(maxHandle)).toEqual({
      href: `https://instagram.com/${maxHandle}`,
      label: `@${maxHandle}`,
    });
    expect(formatInstagram("a".repeat(31))).toBeNull();
    expect(formatInstagram("a..b")).toBeNull();
    expect(formatInstagram(".clinic")).toBeNull();
    expect(formatInstagram("clinic.")).toBeNull();
    expect(formatInstagram("clinic!")).toBeNull();
  });
});
