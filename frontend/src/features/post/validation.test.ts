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
    const { location, address } = formRules.service;
    expect(
      validateService(
        buildServiceForm({ location: "a".repeat(location.maxLength) }),
      ),
    ).toEqual({});
    expect(
      Object.keys(
        validateService(
          buildServiceForm({ location: "a".repeat(location.maxLength + 1) }),
        ),
      ),
    ).toEqual(["location"]);

    expect(validateService(buildServiceForm({ address: "   " }))).toEqual({});
    expect(
      validateService(
        buildServiceForm({ address: "a".repeat(address.maxLength) }),
      ),
    ).toEqual({});
    expect(
      Object.keys(
        validateService(
          buildServiceForm({ address: "a".repeat(address.maxLength + 1) }),
        ),
      ),
    ).toEqual(["address"]);
  });

  it("enforces at least one public contact method", () => {
    expect(
      Object.keys(validateService(buildServiceForm({ contactEmail: "" }))),
    ).toEqual(["contact"]);

    expect(
      Object.keys(
        validateService(
          buildServiceForm({ contactEmail: "   ", kakaoTalk: "   " }),
        ),
      ),
    ).toEqual(["contact"]);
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
    ["kakaoTalk", "immikorea"],
    ["whatsApp", "+82-10-1234-5678"],
    ["instagram", "@seoul.clinic"],
  ] as const)(
    "accepts %s as the sole public contact method",
    (field, value) => {
      expect(
        validateService(buildServiceForm({ contactEmail: "", [field]: value })),
      ).toEqual({});
    },
  );

  it.each([
    ["kakaoTalk", "invalid format", "javascript:alert(1)"],
    [
      "kakaoTalk",
      "over max length",
      `https://pf.kakao.com/${"a".repeat(formRules.service.kakaoTalk.maxLength)}`,
    ],
    ["whatsApp", "invalid format", "12345"],
    [
      "whatsApp",
      "over max length",
      `https://wa.me/821012345678?${"a".repeat(formRules.service.whatsApp.maxLength)}`,
    ],
    ["instagram", "invalid format", "seoul..clinic"],
    [
      "instagram",
      "over max length",
      `https://instagram.com/a?${"a".repeat(formRules.service.instagram.maxLength)}`,
    ],
  ] as const)("rejects %s when %s", (field, _reason, value) => {
    expect(
      Object.keys(validateService(buildServiceForm({ [field]: value }))),
    ).toEqual([field]);
  });
});
