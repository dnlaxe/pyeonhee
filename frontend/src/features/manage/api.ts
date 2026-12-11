import { AppError, throwIfNotOk } from "../../lib/httpError";
import type { ListingKind } from "../listings/types";

type ManageListingStatus = "published" | "removed" | "expired";

export type ManageListing = {
  kind: ListingKind;
  id: string;
  title: string;
  status: ManageListingStatus;
  pinned: boolean;
  createdAt: string;
};

export function isListingKind(value: string | undefined): value is ListingKind {
  return value === "work" || value === "for-sale" || value === "service";
}

function isManageStatus(value: unknown): value is ManageListingStatus {
  return value === "published" || value === "removed" || value === "expired";
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

export function invalidLinkError(): AppError {
  return new AppError(
    "This manage link is invalid or the post is no longer available.",
    {
      tone: "neutral",
      title: "Link not valid",
      detail:
        "This manage link is invalid or the post is no longer available.",
      status: 404,
    },
  );
}

function parseManageListing(raw: unknown): ManageListing {
  if (!isRecord(raw)) {
    throw new AppError("Unexpected response from server.");
  }
  const { kind, id, title, status, pinned, createdAt } = raw;
  if (
    typeof kind !== "string" ||
    !isListingKind(kind) ||
    typeof id !== "string" ||
    typeof title !== "string" ||
    !isManageStatus(status) ||
    typeof pinned !== "boolean" ||
    typeof createdAt !== "string"
  ) {
    throw new AppError("Unexpected response from server.");
  }
  return {
    kind,
    id,
    title,
    status,
    pinned,
    createdAt,
  };
}

export async function fetchManageListing(
  kind: ListingKind,
  id: string,
  token: string,
  signal?: AbortSignal,
): Promise<ManageListing> {
  const res = await fetch("/api/listings/manage", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ kind, id, token }),
    signal,
  });
  if (res.status === 404) {
    throw invalidLinkError();
  }
  throwIfNotOk(res);
  const data: unknown = await res.json();
  return parseManageListing(data);
}

export async function takedownListing(
  kind: ListingKind,
  id: string,
  token: string,
): Promise<void> {
  const res = await fetch("/api/listings/takedown", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ kind, id, token }),
  });
  if (res.status === 404) {
    throw invalidLinkError();
  }
  if (res.status === 409) {
    throw new AppError("This post has already expired or been removed.", {
      tone: "warning",
      title: "Post is no longer live",
      detail: "This post has already expired or been removed.",
      status: 409,
    });
  }
  throwIfNotOk(res);
}
