import { useEffect, useRef, useState } from "react";
import type { Story } from "../api/types";
import { useApp } from "../app/AppContext";
import { copyText } from "../lib/clipboard";
import { storyToMarkdown } from "../lib/markdown";
import { Button } from "./Button";
import { IconCheck, IconCopy } from "./Icons";
import { useToast } from "./Toast";

/** Copie un sujet en Markdown (Obsidian) avec retour visuel « Copié ✓ ». */
export function CopyMarkdownButton({ story, size = "sm", compact }: { story: Story; size?: "sm" | "md"; compact?: boolean }) {
  const { topicName } = useApp();
  const { notify } = useToast();
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const onClick = async () => {
    const ok = await copyText(storyToMarkdown(story, topicName(story.topic)));
    if (ok) {
      setCopied(true);
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCopied(false), 2000);
    } else {
      notify("Copie impossible : le navigateur a refusé l'accès au presse-papiers.", "error");
    }
  };

  return (
    <Button
      variant="toggle"
      size={size}
      tone="success"
      pressed={copied}
      aria-pressed={undefined}
      compactLabel={compact}
      icon={copied ? <IconCheck size={14} /> : <IconCopy size={14} />}
      onClick={onClick}
      title="Copier ce sujet en Markdown (Obsidian)"
      aria-live="polite"
    >
      {copied ? "Copié ✓" : "Copier Markdown"}
    </Button>
  );
}
