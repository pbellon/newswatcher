// Markdown export for stories, ready to paste into Obsidian or plain-text notes.

import type { Story } from "../api/types";
import { formatLongDate, hostname } from "./format";
import { sourceTitleOrFallback } from "./titles";

export interface MarkdownLabels {
  brand: string;
  whyItMatters: string;
  sources: string;
  tags: string;
  watchTag: string;
}

export interface MarkdownExportOptions {
  topicLabel?: string;
  locale: string;
  labels: MarkdownLabels;
}

const DEFAULT_LABELS: MarkdownLabels = {
  brand: "Newswatcher",
  whyItMatters: "Why it matters",
  sources: "Sources",
  tags: "Tags",
  watchTag: "news",
};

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

export function storyToMarkdown(story: Story, options: Partial<MarkdownExportOptions> = {}): string {
  const locale = options.locale ?? "en-US";
  const labels = options.labels ?? DEFAULT_LABELS;
  const lines: string[] = [];

  lines.push(`## ${story.title.trim()}`, "");

  const meta = [formatLongDate(story.edition_date, locale), options.topicLabel ?? story.topic.toUpperCase()].filter(
    Boolean,
  );
  lines.push(`*${meta.join(" · ")}* — ${labels.brand}`, "");

  if (story.hook?.trim()) lines.push(`> ${story.hook.trim()}`, "");
  if (story.summary?.trim()) lines.push(story.summary.trim(), "");
  if (story.why_it_matters?.trim()) lines.push(`**${labels.whyItMatters}:** ${story.why_it_matters.trim()}`, "");

  const sources = (story.sources ?? []).filter((s) => s.url);
  if (sources.length > 0) {
    lines.push(`**${labels.sources}:**`);
    for (const s of sources) {
      const domain = s.domain || hostname(s.url);
      const title = escapeLinkText(sourceTitleOrFallback(s.title, s.url, locale));
      lines.push(`- [${title}](${s.url})${domain && title !== domain ? ` — ${domain}` : ""}`);
    }
    lines.push("");
  }

  const tags = (story.tags ?? []).map(toTag).filter((t) => t.length > 1);
  if (tags.length > 0) {
    const watchTag = toTag(labels.watchTag);
    const allTags = watchTag.length > 1 && !tags.includes(watchTag) ? [watchTag, ...tags] : tags;
    lines.push(`${labels.tags}: ${allTags.join(" ")}`, "");
  }

  return lines.join("\n").trimEnd() + "\n";
}

export function storiesToMarkdown(
  stories: Story[],
  getTopicLabel: (topicId: string) => string | undefined,
  options: Omit<MarkdownExportOptions, "topicLabel">,
): string {
  return stories
    .map((story) => storyToMarkdown(story, { ...options, topicLabel: getTopicLabel(story.topic) }))
    .join("\n---\n\n");
}
