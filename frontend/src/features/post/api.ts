import { AppError, throwIfNotOk } from "../../lib/httpError";
import type { ListingKind } from "../listings/types";

export type PhotoSpec = {
  contentType: string;
  contentLength: number;
};

export type PhotoUpload = {
  key: string;
  uploadUrl: string;
};

export type PendingUpload = {
  file: File;
  uploadUrl: string;
};

export function toPhotoSpec(file: File): PhotoSpec {
  return { contentType: file.type, contentLength: file.size };
}

export type WorkFields = {
  email: string;
  emailOption: string;
  title: string;
  location: string;
  employmentType: string;
  track: string;
  area: string;
  korean: string;
  description: string;
  logo?: PhotoSpec;
  pinned: boolean;
};

export type ForSaleFields = {
  email: string;
  emailOption: string;
  title: string;
  location: string;
  category: string;
  price: string;
  description: string;
  images?: PhotoSpec[];
  pinned: boolean;
};

export type ServiceFields = {
  company: string;
  category: string;
  location: string;
  address?: string;
  email: string;
  contactEmail: string;
  webpage: string;
  kakaoTalk: string;
  whatsApp: string;
  instagram: string;
  message: string;
  logo?: PhotoSpec;
  pinned: boolean;
};

type CreateResult<Errors> =
  | { kind: "created"; id: string; uploads: PhotoUpload[] }
  | { kind: "invalid"; errors: Errors }
  | { kind: "botCheckFailed" };

export async function createListing<Errors>(
  path: string,
  fields: object,
  botCheckToken: string,
): Promise<CreateResult<Errors>> {
  const res = await fetch(`/api${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ...fields, botCheckToken }),
  });

  if (
    res.status === 400 &&
    res.headers.get("Content-Type") === "application/json"
  ) {
    const { errors } = (await res.json()) as { errors: Errors };
    return { kind: "invalid", errors };
  }

  if (res.status === 401) return { kind: "botCheckFailed" };
  if (res.status === 503) {
    throw new AppError(
      "Posting is temporarily paused. Please try again later.",
      {
        tone: "warning",
        title: "Posting paused",
        status: 503,
      },
    );
  }
  if (res.status === 403) {
    throw new AppError(
      "Pinned posts are currently unavailable. Refresh the page to publish for free.",
      {
        tone: "warning",
        title: "Pinning unavailable",
        status: 403,
      },
    );
  }
  throwIfNotOk(res);

  const { id, uploads = [] } = (await res.json()) as {
    id: string;
    uploads?: PhotoUpload[];
  };
  return { kind: "created", id, uploads };
}

export async function uploadAllPhotos(
  items: PendingUpload[],
): Promise<PendingUpload[]> {
  const settled = await Promise.allSettled(
    items.map(async ({ uploadUrl, file }) => {
      const put = await fetch(uploadUrl, {
        method: "PUT",
        headers: { "Content-Type": file.type },
        body: file,
      });
      throwIfNotOk(put);
    }),
  );
  return items.filter((_, i) => settled[i].status === "rejected");
}

export async function publishListing(
  kind: ListingKind,
  id: string,
): Promise<void> {
  const res = await fetch("/api/listings/publish", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ kind, id }),
  });
  if (res.status === 422) {
    throw new AppError(
      "Your photo didn't finish uploading. Return to the form and try again.",
      {
        tone: "warning",
        title: "Photo upload missing",
        status: 422,
      },
    );
  }
  if (res.status === 410) {
    throw new AppError(
      "This post draft has expired. Return to the form to submit again.",
      {
        tone: "warning",
        title: "Draft expired",
        status: 410,
      },
    );
  }
  if (res.status === 409) {
    throw new AppError(
      "This post could not be published because its status changed. Refresh or check your post before trying again.",
      {
        tone: "warning",
        title: "Unable to publish",
        status: 409,
      },
    );
  }
  if (res.status === 402) {
    throw new AppError(
      "Pinned posts require payment before they can be published.",
      {
        tone: "warning",
        title: "Payment required",
        status: 402,
      },
    );
  }
  if (res.status === 503) {
    throw new AppError(
      "Posting is temporarily paused. Please try again later.",
      {
        tone: "warning",
        title: "Posting paused",
        status: 503,
      },
    );
  }
  throwIfNotOk(res);
}
