import { describe, expect, it } from "vitest";
import { formRules } from "../../config";
import { validateService } from "./validation";

function buildServiceForm(overrides: Record<string, string> = {}): FormData {
  const fields: Record<string, string> = {
    company: "Seoul Legal Clinic",
    category: "Visa & Legal",
    location: "Seoul",
    address: "",
    email: "owner@example.com",
    contactEmail: "help@example.com",
    webpage: "",
    kakaoTalk: "",
    whatsApp: "",
    instagram: "",
    message: "a".repeat(formRules.service.message.minLength),
    ...overrides,
  };
  const data = new FormData();
  for (const [key, value] of Object.entries(fields)) {
    data.set(key, value);
  }
  return data;
}

describe("validateService", () => {
  it("accepts a valid baseline service form", () => {
    expect(validateService(buildServiceForm())).toEqual({});
  });

  it("validates required fields and bounds", () => {
    expect(validateService(buildServiceForm({ company: "" })).company).toBeDefined();
    expect(validateService(buildServiceForm({ company: "A" })).company).toBeDefined();
    expect(
      validateService(
        buildServiceForm({
          company: "a".repeat(formRules.service.company.maxLength + 1),
        }),
      ).company,
    ).toBeDefined();

    expect(
      validateService(buildServiceForm({ category: "Astrology" })).category,
    ).toBeDefined();
    expect(
      validateService(buildServiceForm({ location: "" })).location,
    ).toBeDefined();
    expect(
      validateService(buildServiceForm({ email: "name@" })).email,
    ).toBeDefined();
    expect(
      validateService(buildServiceForm({ message: "too short" })).message,
    ).toBeDefined();
  });

  it("validates location max length and optional address bounds", () => {
    expect(
      validateService(buildServiceForm({ location: "a".repeat(40) })),
    ).toEqual({});
    expect(
      Object.keys(
        validateService(buildServiceForm({ location: "a".repeat(41) })),
      ),
    ).toEqual(["location"]);

    expect(validateService(buildServiceForm({ address: "   " }))).toEqual({});
    expect(
      validateService(buildServiceForm({ address: "a".repeat(200) })),
    ).toEqual({});
    expect(
      Object.keys(
        validateService(buildServiceForm({ address: "a".repeat(201) })),
      ),
    ).toEqual(["address"]);
  });

  it("enforces at least one public contact method", () => {
    expect(
      validateService(buildServiceForm({ contactEmail: "" })),
    ).toEqual({ contact: "Add at least one way to reach you." });

    expect(
      validateService(
        buildServiceForm({ contactEmail: "   ", kakaoTalk: "   " }),
      ),
    ).toEqual({ contact: "Add at least one way to reach you." });
  });

  it("validates optional contactEmail and webpage fields", () => {
    expect(
      validateService(
        buildServiceForm({
          contactEmail: "",
          webpage: "https://example.com",
        }),
      ),
    ).toEqual({});
    expect(
      validateService(buildServiceForm({ contactEmail: "bad@" })).contactEmail,
    ).toBeDefined();
    expect(
      validateService(buildServiceForm({ webpage: "example.com" })).webpage,
    ).toBeDefined();
    expect(
      validateService(buildServiceForm({ webpage: "javascript:alert(1)" }))
        .webpage,
    ).toBeDefined();
  });

  it.each([
    "immikorea",
    "@scmhc",
    "@서울클리닉",
    "https://pf.kakao.com/_abc/chat",
    "pf.kakao.com/_abc/chat",
    "open.kakao.com/o/sAbC123",
    "qr.kakao.com/talk/abc123",
    "kko.to/abc123",
    "kko.kakao.com/abc123",
  ])("accepts valid KakaoTalk format: %s", (kakaoTalk) => {
    expect(
      validateService(buildServiceForm({ contactEmail: "", kakaoTalk })),
    ).toEqual({});
  });

  it.each([
    "javascript:alert(1)",
    "ftp://kakao.com/a",
    "example.com/foo",
    "pf.kakao.com/",
    "https://",
    "my id",
    "a",
    `https://pf.kakao.com/${"a".repeat(formRules.service.kakaoTalk.maxLength)}`,
  ])("rejects invalid KakaoTalk format: %s", (kakaoTalk) => {
    const errors = validateService(buildServiceForm({ kakaoTalk }));
    expect(Object.keys(errors)).toEqual(["kakaoTalk"]);
  });

  it.each([
    "+82-10-1234-5678",
    "010 1234 5678",
    "+1 (555) 123-4567",
    "+82\u00a010–1234–5678",
    "https://wa.me/821012345678",
    "https://wa.me/821012345678?text=Hi",
    "https://www.wa.me/+821012345678/?text=hello",
    "wa.me/821012345678",
    "https://api.whatsapp.com/send/?phone=821012345678&text=Hi&type=phone_number",
    "web.whatsapp.com/send?phone=%2B821012345678",
    "https://wa.me/message/ABCDEF123456",
    "wa.me/qr/ABCDEF123456",
    "https://chat.whatsapp.com/AbCdEf123456",
    "chat.whatsapp.com/invite/AbCdEf123456",
  ])("accepts valid WhatsApp format: %s", (whatsApp) => {
    expect(
      validateService(buildServiceForm({ contactEmail: "", whatsApp })),
    ).toEqual({});
  });

  it.each([
    "12345",
    "+1234567890123456",
    "call-1234567",
    "https://evil.com/821012345678",
    "https://api.whatsapp.com/send?text=Hi",
    "https://api.whatsapp.com/send?phone=12345",
    "https://wa.me/foo/bar123456",
    "https://wa.me/message/abc",
    "https://whatsapp.com/about",
    "javascript:1234567",
    `https://wa.me/821012345678?${"a".repeat(formRules.service.whatsApp.maxLength)}`,
  ])("rejects invalid WhatsApp format: %s", (whatsApp) => {
    const errors = validateService(buildServiceForm({ whatsApp }));
    expect(Object.keys(errors)).toEqual(["whatsApp"]);
  });

  it.each([
    "@seoul.clinic",
    "seoul_clinic",
    "https://www.instagram.com/seoul_clinic/",
    "https://instagram.com/seoul.clinic?igsh=abc",
    "instagram.com/seoul_clinic",
    "www.instagram.com/seoul_clinic/?hl=en",
    "https://m.instagram.com/@seoul_clinic/",
    "instagr.am/seoul_clinic",
    "https://instagram.com/seoul_clinic/#",
  ])("accepts valid Instagram format: %s", (instagram) => {
    expect(
      validateService(buildServiceForm({ contactEmail: "", instagram })),
    ).toEqual({});
  });

  it.each([
    ".clinic",
    "clinic.",
    "seoul..clinic",
    "a".repeat(31),
    "https://instagram.com/p/abc123",
    "https://instagram.com/reel/abc123",
    "https://instagram.com/",
    "https://instagram.com/@@seoul_clinic",
    "evilinstagram.com/seoul_clinic",
    "https://evil.com/seoul",
    "javascript:alert(1)",
    `https://instagram.com/a?${"a".repeat(formRules.service.instagram.maxLength)}`,
  ])("rejects invalid Instagram format: %s", (instagram) => {
    const errors = validateService(buildServiceForm({ instagram }));
    expect(Object.keys(errors)).toEqual(["instagram"]);
  });
});
