import { formRules } from "../../config";

export type KakaoContact =
  | { kind: "link"; href: string; label: string }
  | { kind: "id"; value: string };

export type ExternalContact = {
  href: string;
  label: string;
};

const HTTP_PREFIX = /^https?:\/\//i;
const INSTAGRAM_HANDLE = /^[A-Za-z0-9_](?:[A-Za-z0-9._]{0,28}[A-Za-z0-9_])?$/;

function pathSegments(pathname: string): string[] {
  const trimmed = pathname.replace(/^\/+|\/+$/g, "");
  return trimmed ? trimmed.split("/") : [];
}

function parseKnownHostUrl(
  raw: string,
  hosts: ReadonlySet<string>,
): URL | null {
  if (/\s/.test(raw)) return null;
  let candidate = raw;
  if (!HTTP_PREFIX.test(raw)) {
    const lower = raw.toLowerCase();
    const matched = Array.from(hosts).some((host) =>
      lower.startsWith(`${host}/`),
    );
    if (!matched) return null;
    candidate = `https://${raw}`;
  }
  try {
    const url = new URL(candidate);
    if (url.protocol !== "http:" && url.protocol !== "https:") return null;
    if (!hosts.has(url.host.toLowerCase())) return null;
    return url;
  } catch {
    return null;
  }
}

function extractWhatsAppDigits(raw: string): string | null {
  const { phonePattern, minDigits, maxDigits } = formRules.service.whatsApp;
  if (!phonePattern.test(raw)) return null;
  const digits = raw.replace(/\D/g, "");
  if (digits.length < minDigits || digits.length > maxDigits) return null;
  return digits;
}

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
  const { schemelessUrlPattern, idPattern } = formRules.service.kakaoTalk;
  if (HTTP_PREFIX.test(trimmed)) {
    const href = safeHttpUrl(trimmed);
    return href ? { kind: "link", href, label: href } : null;
  }
  if (schemelessUrlPattern.test(trimmed)) {
    const href = safeHttpUrl(`https://${trimmed}`);
    return href ? { kind: "link", href, label: href } : null;
  }
  if (!idPattern.test(trimmed)) return null;
  return { kind: "id", value: trimmed };
}

export function formatWhatsApp(raw?: string): ExternalContact | null {
  const trimmed = raw?.trim() ?? "";
  if (!trimmed) return null;

  const { codePattern, hosts } = formRules.service.whatsApp;
  const url = parseKnownHostUrl(trimmed, hosts);
  if (url) {
    const host = url.host.toLowerCase();
    const segments = pathSegments(url.pathname);
    if (host === "wa.me" || host === "www.wa.me") {
      if (segments.length === 1) {
        const digits = extractWhatsAppDigits(segments[0]);
        return digits
          ? { href: `https://wa.me/${digits}`, label: `+${digits}` }
          : null;
      }
      if (
        segments.length === 2 &&
        (segments[0] === "message" || segments[0] === "qr") &&
        codePattern.test(segments[1])
      ) {
        const href = `https://wa.me/${segments[0]}/${segments[1]}`;
        return { href, label: href };
      }
      return null;
    }
    if (
      host === "api.whatsapp.com" ||
      host === "web.whatsapp.com" ||
      host === "whatsapp.com" ||
      host === "www.whatsapp.com"
    ) {
      if (segments.length !== 1 || segments[0].toLowerCase() !== "send") {
        return null;
      }
      const phone = (url.searchParams.get("phone") ?? "").trim();
      const digits = extractWhatsAppDigits(phone);
      return digits
        ? { href: `https://wa.me/${digits}`, label: `+${digits}` }
        : null;
    }
    if (host === "chat.whatsapp.com") {
      const code =
        segments.length === 1
          ? segments[0]
          : segments.length === 2 && segments[0].toLowerCase() === "invite"
            ? segments[1]
            : "";
      if (!codePattern.test(code)) return null;
      const href = `https://chat.whatsapp.com/${code}`;
      return { href, label: href };
    }
    return null;
  }

  if (HTTP_PREFIX.test(trimmed)) return null;
  const digits = extractWhatsAppDigits(trimmed);
  if (!digits) return null;
  return { href: `https://wa.me/${digits}`, label: trimmed };
}

export function formatInstagram(raw?: string): ExternalContact | null {
  const trimmed = raw?.trim() ?? "";
  if (!trimmed) return null;

  let handle: string;
  const url = parseKnownHostUrl(trimmed, formRules.service.instagram.hosts);
  if (url) {
    const segments = pathSegments(url.pathname);
    if (segments.length !== 1) return null;
    handle = segments[0].replace(/^@/, "");
  } else {
    if (HTTP_PREFIX.test(trimmed)) return null;
    handle = trimmed.replace(/^@/, "");
  }

  if (!INSTAGRAM_HANDLE.test(handle) || handle.includes("..")) return null;
  return { href: `https://instagram.com/${handle}`, label: `@${handle}` };
}
