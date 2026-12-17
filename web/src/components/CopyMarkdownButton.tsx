import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Story } from "../api/types";
import { copyText } from "../lib/clipboard";
import { storyToMarkdown } from "../lib/markdown";
import { Button } from "./Button";
import { IconCheck, IconCopy } from "./Icons";

export interface CopyMarkdownButtonProps {
  story: Story;
  topicLabel?: string;
  locale?: string;
  size?: "sm" | "md";
  compact?: boolean;
  onCopyError?: () => void;
}

/** Copies a story as Obsidian-ready Markdown with localized confirmation feedback. */
export function CopyMarkdownButton({
  story,
  topicLabel,
  locale = "en-US",
  size = "sm",
  compact,
  onCopyError,
}: CopyMarkdownButtonProps) {
  const { t } = useTranslation();
  const [status, setStatus] = useState<"idle" | "copied" | "failed">("idle");
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const onClick = async () => {
    const markdown = storyToMarkdown(story, {
      topicLabel,
      locale,
      labels: {
        brand: t("app.brand"),
        whyItMatters: t("story.whyItMatters"),
        sources: t("story.sources"),
        tags: t("story.tags"),
        watchTag: t("story.markdownWatchTag"),
      },
    });
    const ok = await copyText(markdown);
    window.clearTimeout(timer.current);
    if (ok) {
      setStatus("copied");
      timer.current = window.setTimeout(() => setStatus("idle"), 2000);
    } else {
      setStatus("failed");
      onCopyError?.();
      timer.current = window.setTimeout(() => setStatus("idle"), 2500);
    }
  };

  const label =
    status === "copied" ? t("story.copied") : status === "failed" ? t("story.copyFailed") : t("story.copyMarkdown");

  return (
    <Button
      variant="toggle"
      size={size}
      tone="success"
      pressed={status === "copied"}
      aria-pressed={undefined}
      compactLabel={compact}
      icon={status === "copied" ? <IconCheck size={14} /> : <IconCopy size={14} />}
      onClick={onClick}
      title={t("story.copyMarkdownTitle")}
      aria-live="polite"
    >
      {label}
    </Button>
  );
}
