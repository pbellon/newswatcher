import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { DEFAULT_TOPICS, makeStory } from "../test/fixtures";
import { renderWithI18n } from "../test/render";
import { HandledSection } from "./HandledSection";
import type { StoryPatchFn } from "./StoryCard";

describe("HandledSection", () => {
  it("renders nothing when there are no handled stories", () => {
    const { container } = renderWithI18n(
      <HandledSection stories={[]} topics={DEFAULT_TOPICS} onPatch={vi.fn<StoryPatchFn>()} />,
    );
    expect(container.firstChild).toBeNull();
  });

  it("starts collapsed with counts, expands most-recent first, and restores stories", async () => {
    const user = userEvent.setup();
    const onPatch = vi.fn<StoryPatchFn>();
    const olderRead = makeStory({ id: 1, title: "Older read story", read_at: "2026-12-16T08:00:00Z" });
    const newerDismissed = makeStory({ id: 2, title: "Newer dismissed story", dismissed_at: "2026-12-16T09:00:00Z" });

    renderWithI18n(<HandledSection stories={[olderRead, newerDismissed]} topics={DEFAULT_TOPICS} onPatch={onPatch} />);

    const toggle = screen.getByRole("button", { name: /Read or dismissed/i });
    expect(toggle).toHaveAttribute("aria-expanded", "false");
    expect(toggle).toHaveTextContent("2");
    expect(toggle).toHaveTextContent("1 read · 1 dismissed");

    await user.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "true");

    const headings = screen.getAllByRole("heading", { level: 3 }).map((el) => el.textContent);
    expect(headings).toEqual(["Newer dismissed story", "Older read story"]);

    const restoreButtons = screen.getAllByRole("button", { name: "Restore" });
    await user.click(restoreButtons[0]);
    expect(onPatch).toHaveBeenCalledWith(newerDismissed, { dismissed: false });
  });
});
