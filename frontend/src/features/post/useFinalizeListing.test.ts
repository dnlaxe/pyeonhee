import { describe, expect, it } from "vitest";
import { AppError } from "../../lib/httpError";
import { isNonRetryablePublishError } from "./useFinalizeListing";

describe("isNonRetryablePublishError", () => {
  it("treats 422 and 410 AppErrors as non-retryable", () => {
    expect(
      isNonRetryablePublishError(new AppError("spam", { status: 422 })),
    ).toBe(true);
    expect(
      isNonRetryablePublishError(new AppError("expired", { status: 410 })),
    ).toBe(true);
  });

  it("treats transient statuses and generic errors as retryable", () => {
    expect(
      isNonRetryablePublishError(new AppError("server", { status: 500 })),
    ).toBe(false);
    expect(
      isNonRetryablePublishError(new AppError("paused", { status: 503 })),
    ).toBe(false);
    expect(isNonRetryablePublishError(new Error("network down"))).toBe(false);
  });
});
