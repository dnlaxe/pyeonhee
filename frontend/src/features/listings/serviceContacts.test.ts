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
    expect(formatKakaoTalk("@scmhc")).toEqual({
      kind: "id",
      value: "@scmhc",
    });
    expect(formatKakaoTalk("@서울클리닉")).toEqual({
      kind: "id",
      value: "@서울클리닉",
    });
  });

  it("formats scheme-less known KakaoTalk links into https links", () => {
    expect(formatKakaoTalk("pf.kakao.com/_abc/chat")).toEqual({
      kind: "link",
      href: "https://pf.kakao.com/_abc/chat",
      label: "https://pf.kakao.com/_abc/chat",
    });
    expect(formatKakaoTalk("open.kakao.com/o/sAbC123")).toEqual({
      kind: "link",
      href: "https://open.kakao.com/o/sAbC123",
      label: "https://open.kakao.com/o/sAbC123",
    });
    expect(formatKakaoTalk("qr.kakao.com/talk/abc123")).toEqual({
      kind: "link",
      href: "https://qr.kakao.com/talk/abc123",
      label: "https://qr.kakao.com/talk/abc123",
    });
    expect(formatKakaoTalk("kko.to/abc123")).toEqual({
      kind: "link",
      href: "https://kko.to/abc123",
      label: "https://kko.to/abc123",
    });
    expect(formatKakaoTalk("kko.kakao.com/abc123")).toEqual({
      kind: "link",
      href: "https://kko.kakao.com/abc123",
      label: "https://kko.kakao.com/abc123",
    });
  });

  it("rejects invalid IDs, non-HTTP schemes, and non-Kakao bare domains", () => {
    expect(formatKakaoTalk("a")).toBeNull();
    expect(formatKakaoTalk("my id")).toBeNull();
    expect(formatKakaoTalk("javascript:alert(1)")).toBeNull();
    expect(formatKakaoTalk("ftp://kakao.com/a")).toBeNull();
    expect(formatKakaoTalk("example.com/foo")).toBeNull();
    expect(formatKakaoTalk("pf.kakao.com/")).toBeNull();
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
    expect(formatWhatsApp("+82\u00a010–1234–5678")).toEqual({
      href: "https://wa.me/821012345678",
      label: "+82\u00a010–1234–5678",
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
    expect(formatWhatsApp("wa.me/821012345678")).toEqual({
      href: "https://wa.me/821012345678",
      label: "+821012345678",
    });
    expect(formatWhatsApp("www.wa.me/+82-10-1234-5678?text=Hi")).toEqual({
      href: "https://wa.me/821012345678",
      label: "+821012345678",
    });
  });

  it("formats api/web whatsapp.com send links into normalized wa.me links", () => {
    expect(
      formatWhatsApp(
        "https://api.whatsapp.com/send/?phone=821012345678&text=Hi&type=phone_number",
      ),
    ).toEqual({
      href: "https://wa.me/821012345678",
      label: "+821012345678",
    });
    expect(
      formatWhatsApp("web.whatsapp.com/send?phone=%2B821012345678"),
    ).toEqual({
      href: "https://wa.me/821012345678",
      label: "+821012345678",
    });
  });

  it("formats WhatsApp Business message, qr, and group invite links", () => {
    expect(formatWhatsApp("https://wa.me/message/ABCDEF123456")).toEqual({
      href: "https://wa.me/message/ABCDEF123456",
      label: "https://wa.me/message/ABCDEF123456",
    });
    expect(formatWhatsApp("wa.me/qr/ABCDEF123456")).toEqual({
      href: "https://wa.me/qr/ABCDEF123456",
      label: "https://wa.me/qr/ABCDEF123456",
    });
    expect(formatWhatsApp("https://chat.whatsapp.com/AbCdEf123456")).toEqual({
      href: "https://chat.whatsapp.com/AbCdEf123456",
      label: "https://chat.whatsapp.com/AbCdEf123456",
    });
    expect(formatWhatsApp("chat.whatsapp.com/invite/AbCdEf123456")).toEqual({
      href: "https://chat.whatsapp.com/AbCdEf123456",
      label: "https://chat.whatsapp.com/AbCdEf123456",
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

  it("rejects invalid phone strings and unsupported WhatsApp URLs", () => {
    expect(formatWhatsApp("call-1234567")).toBeNull();
    expect(formatWhatsApp("javascript:1234567")).toBeNull();
    expect(formatWhatsApp("https://api.whatsapp.com/send?text=Hi")).toBeNull();
    expect(formatWhatsApp("https://api.whatsapp.com/send?phone=12345")).toBeNull();
    expect(formatWhatsApp("https://wa.me/foo/bar123456")).toBeNull();
    expect(formatWhatsApp("https://wa.me/message/abc")).toBeNull();
    expect(formatWhatsApp("https://whatsapp.com/about")).toBeNull();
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
    expect(formatInstagram("https://instagram.com/clinic_seoul/#")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
  });

  it("formats scheme-less profile URLs and instagr.am short links", () => {
    expect(formatInstagram("instagram.com/clinic_seoul")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
    expect(formatInstagram("www.instagram.com/clinic_seoul/?hl=en")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
    expect(formatInstagram("m.instagram.com/@clinic_seoul/")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
    expect(formatInstagram("instagr.am/clinic_seoul")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
    expect(formatInstagram("https://instagr.am/clinic_seoul")).toEqual({
      href: "https://instagram.com/clinic_seoul",
      label: "@clinic_seoul",
    });
  });

  it("rejects non-Instagram hosts and non-profile paths", () => {
    expect(formatInstagram("https://evil.com/clinic_seoul")).toBeNull();
    expect(formatInstagram("evilinstagram.com/clinic_seoul")).toBeNull();
    expect(formatInstagram("https://instagram.com/")).toBeNull();
    expect(formatInstagram("https://instagram.com/p/abc123")).toBeNull();
    expect(formatInstagram("https://instagram.com/reel/abc123")).toBeNull();
    expect(formatInstagram("https://instagram.com/@@clinic_seoul")).toBeNull();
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
