import { describe, expect, it } from "vitest";
import { makeStory } from "../test/fixtures";
import { storiesToMarkdown, storyToMarkdown } from "./markdown";

describe("markdown export", () => {
  it("formats a complete story in English with escaped source titles and tags", () => {
    const story = makeStory({
      title: "Kernel 7.0 lands Rust driver milestones",
      edition_date: "2026-12-16",
      topic: "dev",
      hook: "Core subsystem bindings enter mainline.",
      summary: "Linux 7.0 merges major Rust abstractions for block and network drivers.",
      why_it_matters: "Reduces memory-safety bugs in privileged kernel code.",
      sources: [
        {
          title: "[LWN] Kernel 7.0 release notes",
          url: "https://lwn.net/Articles/1000001/",
          domain: "lwn.net",
        },
        {
          title: "kernel.org",
          url: "https://kernel.org/news/linux-seven-rust-drivers-merged",
          domain: "kernel.org",
        },
      ],
      tags: ["Linux", "Rust Safety", "news"],
    });

    const md = storyToMarkdown(story, {
      topicLabel: "Software Development",
      locale: "en-US",
      labels: {
        brand: "Newswatcher",
        whyItMatters: "Why it matters",
        sources: "Sources",
        tags: "Tags",
        watchTag: "news",
      },
    });

    expect(md).toContain("## Kernel 7.0 lands Rust driver milestones");
    expect(md).toContain("*Wednesday, December 16, 2026 · Software Development* — Newswatcher");
    expect(md).toContain("> Core subsystem bindings enter mainline.");
    expect(md).toContain("**Why it matters:** Reduces memory-safety bugs in privileged kernel code.");
    expect(md).toContain("- [\\[LWN\\] Kernel 7.0 release notes](https://lwn.net/Articles/1000001/) — lwn.net");
    expect(md).toContain(
      "- [Linux seven rust drivers merged](https://kernel.org/news/linux-seven-rust-drivers-merged) — kernel.org",
    );
    expect(md).toContain("Tags: #linux #rust-safety #news");
  });

  it("supports localized French labels and joins batches with horizontal rules", () => {
    const a = makeStory({ id: 1, title: "Premier sujet", tags: ["sécurité"] });
    const b = makeStory({ id: 2, title: "Second sujet", sources: [], tags: [], why_it_matters: "" });

    const md = storiesToMarkdown([a, b], () => "Sécurité informatique", {
      locale: "fr-FR",
      labels: {
        brand: "Newswatcher",
        whyItMatters: "Pourquoi ça compte",
        sources: "Sources",
        tags: "Tags",
        watchTag: "veille",
      },
    });

    expect(md).toContain("*Mercredi 16 décembre 2026 · Sécurité informatique* — Newswatcher");
    expect(md).toContain("**Pourquoi ça compte:**");
    expect(md).toContain("Tags: #veille #securite");
    expect(md).toContain("\n---\n\n## Second sujet");
  });
});
