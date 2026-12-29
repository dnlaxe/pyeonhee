import { describe, expect, it } from "vitest";
import { AppError, listingUnprocessableError } from "./httpError";

describe("listingUnprocessableError", () => {
  it("returns a moderation error for spam_blocked JSON with a server message", async () => {
    const res = new Response(
      JSON.stringify({
        code: "spam_blocked",
        message: "Flagged as automated spam.",
      }),
      { status: 422, headers: { "Content-Type": "application/json" } },
    );

    const err = await listingUnprocessableError(res);
    expect(err).toBeInstanceOf(AppError);
    expect(err.status).toBe(422);
    expect(err.tone).toBe("warning");
    expect(err.title).toBe("Unable to publish");
    expect(err.message).toBe("Flagged as automated spam.");
  });

  it("falls back to default moderation copy when spam_blocked message is blank", async () => {
    const res = new Response(
      JSON.stringify({ code: "spam_blocked", message: "   " }),
      {
        status: 422,
        headers: { "Content-Type": "application/json; charset=utf-8" },
      },
    );

    const err = await listingUnprocessableError(res);
    expect(err.title).toBe("Unable to publish");
    expect(err.status).toBe(422);
    expect(err.message).toContain("spam");
  });

  it("returns photo upload missing error for plain-text 422 responses", async () => {
    const res = new Response("photo upload missing\n", {
      status: 422,
      headers: { "Content-Type": "text/plain; charset=utf-8" },
    });

    const err = await listingUnprocessableError(res);
    expect(err.title).toBe("Photo upload missing");
    expect(err.tone).toBe("warning");
    expect(err.status).toBe(422);
    expect(err.message).toContain("photo");
  });

  it("falls back cleanly to photo upload missing on unrelated or malformed JSON", async () => {
    const other = new Response(JSON.stringify({ code: "other" }), {
      status: 422,
      headers: { "Content-Type": "application/json" },
    });
    const malformed = new Response("{not-json", {
      status: 422,
      headers: { "Content-Type": "application/json" },
    });

    const errOther = await listingUnprocessableError(other);
    const errMalformed = await listingUnprocessableError(malformed);

    expect(errOther.title).toBe("Photo upload missing");
    expect(errOther.status).toBe(422);
    expect(errMalformed.title).toBe("Photo upload missing");
    expect(errMalformed.status).toBe(422);
  });
});
