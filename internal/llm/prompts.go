package llm

import (
	"fmt"
	"strings"
)

func isNoStoriesNotes(notes string) bool {
	trimmed := strings.TrimSpace(notes)
	if trimmed == "" {
		return true
	}
	return strings.EqualFold(trimmed, "NONE") || strings.EqualFold(trimmed, "NONE.")
}

func buildTopicSystemPrompt(profile, language string) string {
	var b strings.Builder
	b.WriteString("You are the news research engine for Newswatcher.\n")
	if language != "" {
		fmt.Fprintf(&b, "Mandatory output language: %s.\n", language)
	}
	b.WriteString("You MUST use the Google Search tool to research and verify every recent news item (never answer solely from memory).\n")
	b.WriteString("Respond in plain text (NOT JSON): write concise, factual research notes with one short numbered item per distinct story covering what happened, key entities, concrete versions/numbers, the exact event or announcement date when stated in sources, and why it matters technically (3 to 5 sentences per story; final headline/hook/summary/tag formatting happens in a downstream synthesis step).\n")
	b.WriteString("Do NOT include any URLs or markdown links in your text (sources are attributed automatically via grounding metadata).\n")
	b.WriteString("If no notable stories meet the topic guidelines today, respond with exactly: NONE\n")
	if strings.TrimSpace(profile) != "" {
		b.WriteString("\n--- EDITORIAL PROFILE ---\n")
		b.WriteString(profile)
		b.WriteString("\n")
	}
	return b.String()
}

func buildTopicUserPrompt(req TopicSearchRequest, maxStories int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Edition date: %s\n", req.Date)
	fmt.Fprintf(&b, "Domain: %s\n", req.DomainName)
	fmt.Fprintf(&b, "Target topic: %s (id: %s)\n", req.TopicName, req.TopicID)
	if req.TopicDescription != "" {
		fmt.Fprintf(&b, "Scope: %s\n", req.TopicDescription)
	}
	if len(req.TopicGuidelines) > 0 {
		b.WriteString("\nTopic-specific editorial guidelines:\n")
		for _, g := range req.TopicGuidelines {
			if trimmed := strings.TrimSpace(g); trimmed != "" {
				fmt.Fprintf(&b, "- %s\n", trimmed)
			}
		}
	}
	fmt.Fprintf(&b, "\nRun multiple targeted Google searches for notable developments from the last 24 to 48 hours on this topic, then report up to %d distinct, verified, high-signal stories as concise plain-text research notes.\n", maxStories)
	b.WriteString("Include the exact date of each announcement or event when stated in sources.\n")
	b.WriteString("If fewer solid stories exist today, report only the ones genuinely worth reading (never pad with noise). If none qualify, respond with exactly: NONE\n")

	if len(req.RecentTitles) > 0 {
		b.WriteString("\nStories already covered in recent editions (skip unless there is a major new factual development):\n")
		for _, r := range req.RecentTitles {
			fmt.Fprintf(&b, "- [%s | %s] %s\n", r.Date, r.Topic, r.Title)
		}
	}
	return b.String()
}

func buildSynthesisSystemPrompt(profile, language string, topCount int) string {
	if topCount <= 0 {
		topCount = 3
	}
	var b strings.Builder
	b.WriteString("You are the managing editor of Newswatcher.\n")
	if language != "" {
		fmt.Fprintf(&b, "Mandatory output language: %s.\n", language)
	}
	fmt.Fprintf(&b, "Your mission: consolidate the per-topic grounded research notes into a cohesive, deduplicated daily edition in valid JSON matching the provided schema, with exactly %d stories ranked \"top\" (or fewer if total unique stories is smaller), and the remaining stories ranked \"standard\" or \"brief\".\n", topCount)
	b.WriteString("Strict rules:\n")
	b.WriteString("- Never invent any story, fact, or source absent from the provided research notes.\n")
	b.WriteString("- Inline citations like [S1][S2] in the notes refer to verified sources in the Source Legend. For each output story, you MUST list the exact integer source IDs supporting that story in `source_ids` (e.g. [S1][S4] -> [1, 4]; when merging cross-topic duplicates, combine all supporting source IDs).\n")
	b.WriteString("- Only cite source IDs from the Source Legend that actually support the story's claims; never fabricate IDs.\n")
	b.WriteString("- Respect each topic's configured max_stories cap and never pad with low-signal items.\n")
	b.WriteString("- Do NOT include any URLs or [S#] citation markers in text fields (`title`, `hook`, `summary`, `why_it_matters`, `tags`).\n")
	b.WriteString("- Assign ascending integer `rank` values starting at 1 within each importance tier.\n")
	if strings.TrimSpace(profile) != "" {
		b.WriteString("\n--- EDITORIAL PROFILE ---\n")
		b.WriteString(profile)
		b.WriteString("\n")
	}
	return b.String()
}

func buildSynthesisUserPrompt(req SynthesisRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Edition date: %s\n", req.Date)
	fmt.Fprintf(&b, "Domain: %s\n", req.DomainName)
	fmt.Fprintf(&b, "Valid topic IDs: %s\n", strings.Join(req.ValidTopicIDs, ", "))
	fmt.Fprintf(&b, "Target \"top\" story count: %d\n", req.TopCount)
	if len(req.ExcludedTopTopicIDs) > 0 {
		fmt.Fprintf(&b, "Topics excluded from \"top\" tier (MUST NEVER be ranked \"top\"; assign \"standard\" or \"brief\" only): %s\n", strings.Join(req.ExcludedTopTopicIDs, ", "))
	}
	if len(req.TopicPriorityOrder) > 0 {
		fmt.Fprintf(&b, "Topic priority for \"top\" selection (highest to lowest — strongly prefer higher-priority topics for \"top\"; lower-priority topics should only enter \"top\" for an exceptionally major event): %s\n", strings.Join(req.TopicPriorityOrder, " > "))
	}

	if len(req.RecentTitles) > 0 {
		b.WriteString("\nStories already covered recently (drop simple repeats with no major new development):\n")
		for _, r := range req.RecentTitles {
			fmt.Fprintf(&b, "- [%s | %s] %s\n", r.Date, r.Topic, r.Title)
		}
	}

	if len(req.Sources) > 0 {
		b.WriteString("\nSource Legend (use only these integer IDs in `source_ids`):\n")
		for _, src := range req.Sources {
			domain := strings.TrimSpace(src.Domain)
			title := strings.TrimSpace(src.Title)
			switch {
			case domain != "" && title != "" && !strings.EqualFold(title, domain) && !strings.EqualFold(strings.TrimPrefix(title, "www."), domain):
				fmt.Fprintf(&b, "- [S%d] %s — %s\n", src.ID, domain, title)
			case domain != "":
				fmt.Fprintf(&b, "- [S%d] %s\n", src.ID, domain)
			default:
				fmt.Fprintf(&b, "- [S%d] %s\n", src.ID, title)
			}
		}
	}

	b.WriteString("\nCollected research notes by topic (inline [S#] markers link claims to the Source Legend):\n")
	for _, tn := range req.TopicNotes {
		label := tn.TopicID
		if tn.TopicName != "" {
			label = fmt.Sprintf("%s (%s)", tn.TopicID, tn.TopicName)
		}
		if tn.MaxStories > 0 {
			fmt.Fprintf(&b, "\n=== Topic: %s | max_stories: %d ===\n", label, tn.MaxStories)
		} else {
			fmt.Fprintf(&b, "\n=== Topic: %s ===\n", label)
		}
		b.WriteString(strings.TrimSpace(tn.Notes))
		b.WriteString("\n")
		if len(tn.SourceIDs) > 0 {
			tags := make([]string, len(tn.SourceIDs))
			for i, id := range tn.SourceIDs {
				tags[i] = fmt.Sprintf("[S%d]", id)
			}
			fmt.Fprintf(&b, "Topic source IDs: %s\n", strings.Join(tags, ", "))
		}
	}
	return b.String()
}
