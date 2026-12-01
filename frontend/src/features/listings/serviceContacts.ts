export type KakaoContact =
  | { kind: "link"; href: string; label: string }
  | { kind: "id"; value: string };

export type ExternalContact = {
  href: string;
  label: string;
};

const HTTP_PREFIX = /^https?:\/\//i;
const INSTAGRAM_HANDLE = /^[A-Za-z0-9_](?:[A-Za-z0-9._]{0,28}[A-Za-z0-9_])?$/;
const INSTAGRAM_HOSTS = new Set([
  "instagram.com",
  "www.instagram.com",
  "m.instagram.com",
]);

export function safeHttpUrl(raw?: string): string | null {
  const trimmed = raw?.trim() ?? "";
  if (!trimmed || /\s/.test(trimmed)) return null;
  try {
    const url = new URL(trimmed);
    if (url.protocol !== "http:" && url.protocol !== "https:") return null;
    return trimmed;
  } catch {
    return null;
  }
}

export function formatKakaoTalk(raw?: string): KakaoContact | null {
  const trimmed = raw?.trim() ?? "";
  if (!trimmed) return null;
  if (HTTP_PREFIX.test(trimmed)) {
    const href = safeHttpUrl(trimmed);
    return href ? { kind: "link", href, label: href } : null;
  }
  return { kind: "id", value: trimmed };
}

export function formatWhatsApp(raw?: string): ExternalContact | null {
  const trimmed = raw?.trim() ?? "";
  if (!trimmed) return null;

  if (HTTP_PREFIX.test(trimmed)) {
    try {
      const url = new URL(trimmed);
      const host = url.hostname.toLowerCase();
      if (
        (url.protocol !== "http:" && url.protocol !== "https:") ||
        (host !== "wa.me" && host !== "www.wa.me")
      ) {
        return null;
      }
      const digits = url.pathname.replace(/\D/g, "");
      if (digits.length < 7 || digits.length > 15) return null;
      return { href: `https://wa.me/${digits}`, label: `+${digits}` };
    } catch {
      return null;
    }
  }

  const digits = trimmed.replace(/\D/g, "");
  if (digits.length < 7 || digits.length > 15) return null;
  return { href: `https://wa.me/${digits}`, label: trimmed };
}

export function formatInstagram(raw?: string): ExternalContact | null {
  const trimmed = raw?.trim() ?? "";
  if (!trimmed) return null;

  let handle = trimmed.replace(/^@/, "");
  if (HTTP_PREFIX.test(trimmed)) {
    try {
      const url = new URL(trimmed);
      if (
        (url.protocol !== "http:" && url.protocol !== "https:") ||
        !INSTAGRAM_HOSTS.has(url.hostname.toLowerCase())
      ) {
        return null;
      }
      const segments = url.pathname.split("/").filter(Boolean);
      if (segments.length !== 1) return null;
      handle = segments[0].replace(/^@/, "");
    } catch {
      return null;
    }
  }

  if (!INSTAGRAM_HANDLE.test(handle) || handle.includes("..")) return null;
  return { href: `https://instagram.com/${handle}`, label: `@${handle}` };
}
