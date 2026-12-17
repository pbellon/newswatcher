import { describe, expect, it } from "vitest";
import { readableSourceTitle, sourceTitleOrFallback } from "./titles";

describe("source title helpers", () => {
  it("preserves explicit human-readable titles", () => {
    expect(readableSourceTitle("Ars Technica Deep Dive", "https://arstechnica.com/post/123")).toBe(
      "Ars Technica Deep Dive",
    );
  });

  it("derives readable titles from URL slugs when Gemini returns a bare domain", () => {
    expect(
      readableSourceTitle(
        "wvia.org",
        "https://www.wvia.org/news/2026-12-16/states-sue-openai-and-anthropic-over-safety.html",
        "en-US",
      ),
    ).toBe("States sue openai and anthropic over safety");
  });

  it("returns null for bare domains with non-descriptive ID paths and falls back cleanly", () => {
    const opaqueUrl = "https://www.admin.ch/gov/en/start/documentation/media-releases.msg-id-102938.html";
    expect(readableSourceTitle("admin.ch", "https://www.admin.ch/fr/newnsb/e49tO-t4z6Nk")).toBeNull();
    expect(sourceTitleOrFallback("admin.ch", "https://www.admin.ch/fr/newnsb/e49tO-t4z6Nk")).toBe(
      "admin.ch/fr/newnsb/e49tO-t4z6Nk",
    );
    expect(sourceTitleOrFallback("", opaqueUrl)).toContain("admin.ch/");
    expect(sourceTitleOrFallback("", "https://example.org/")).toBe("example.org");
    expect(sourceTitleOrFallback("", "not a url")).toBe("not a url");
  });
});
