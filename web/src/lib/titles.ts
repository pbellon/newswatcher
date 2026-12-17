// Readable titles for grounding sources: Gemini grounding often returns a bare
// domain name ("wvia.org") as the title, so we derive a readable label from the
// URL path slug when informative.

import { hostname } from "./format";

function looksLikeDomain(title: string): boolean {
  const t = title.trim();
  return !/\s/.test(t) && /^[a-z0-9-]+(\.[a-z0-9-]+)+$/i.test(t);
}

function slugTitle(url: string, locale: string): string | null {
  let path: string;
  try {
    path = new URL(url).pathname;
  } catch {
    return null;
  }
  const segments = path
    .split("/")
    .map((s) => {
      try {
        return decodeURIComponent(s);
      } catch {
        return s;
      }
    })
    .map((s) => s.replace(/\.(html?|php|aspx?)$/i, ""))
    .filter(Boolean)
    .reverse();

  for (const seg of segments) {
    const words = seg.split(/[-_+]+/).filter((w) => w && !/^\d+$/.test(w) && !/^[0-9a-f]{6,}$/i.test(w));
    const alpha = words.filter((w) => /^[\p{L}][\p{L}'’]*\d*$/u.test(w));
    if (words.length >= 3 && alpha.length / words.length >= 0.7) {
      const text = words.join(" ");
      return text.charAt(0).toLocaleUpperCase(locale) + text.slice(1);
    }
  }
  return null;
}

/** Displayable source title, or `null` when only the domain is known. */
export function readableSourceTitle(title: string | null | undefined, url: string, locale = "en-US"): string | null {
  const t = (title ?? "").trim();
  if (t && !looksLikeDomain(t)) return t;
  return slugTitle(url, locale);
}

/** Displayable source title, falling back to `hostname + path`. */
export function sourceTitleOrFallback(title: string | null | undefined, url: string, locale = "en-US"): string {
  const readable = readableSourceTitle(title, url, locale);
  if (readable) return readable;
  try {
    const u = new URL(url);
    const path = u.pathname.replace(/\/$/, "");
    return path && path !== "/"
      ? `${hostname(url)}${path.length > 48 ? `${path.slice(0, 47)}…` : path}`
      : hostname(url);
  } catch {
    return url;
  }
}
