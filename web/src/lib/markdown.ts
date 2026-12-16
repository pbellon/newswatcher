// Export Markdown d'un sujet, prêt à coller dans Obsidian.

import type { Story } from "../api/types";
import { formatLongDate, hostname } from "./format";
import { sourceTitleOrFallback } from "./titles";

function escapeLinkText(s: string): string {
  return s.replace(/([[\]])/g, "\\$1").trim();
}

function toTag(tag: string): string {
  return (
    "#" +
    tag
      .trim()
      .toLowerCase()
      .normalize("NFD")
      .replace(/[\u0300-\u036f]/g, "")
      .replace(/[^a-z0-9/_-]+/g, "-")
      .replace(/^-+|-+$/g, "")
  );
}

export function storyToMarkdown(story: Story, topicName?: string): string {
  const lines: string[] = [];
  lines.push(`## ${story.title.trim()}`, "");

  const meta = [formatLongDate(story.edition_date), topicName ?? story.topic.toUpperCase()].filter(Boolean);
  lines.push(`*${meta.join(" · ")}* — Newswatcher`, "");

  if (story.hook?.trim()) lines.push(`> ${story.hook.trim()}`, "");
  if (story.summary?.trim()) lines.push(story.summary.trim(), "");
  if (story.why_it_matters?.trim()) lines.push(`**Pourquoi ça compte :** ${story.why_it_matters.trim()}`, "");

  const sources = (story.sources ?? []).filter((s) => s.url);
  if (sources.length > 0) {
    lines.push("**Sources :**");
    for (const s of sources) {
      const domain = s.domain || hostname(s.url);
      const title = escapeLinkText(sourceTitleOrFallback(s.title, s.url));
      lines.push(`- [${title}](${s.url})${domain && title !== domain ? ` — ${domain}` : ""}`);
    }
    lines.push("");
  }

  const tags = (story.tags ?? []).map(toTag).filter((t) => t.length > 1);
  if (tags.length > 0) lines.push(`Tags : ${["#veille", ...tags].join(" ")}`, "");

  return lines.join("\n").trimEnd() + "\n";
}
