import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { makeStory } from "../test/fixtures";
import { renderWithI18n } from "../test/render";
import { StoryCard } from "./StoryCard";
import type { StoryPatchFn } from "./StoryCard";

describe("StoryCard", () => {
  it("expands on click, records viewed state, and reveals full content + Copy Markdown", async () => {
    const user = userEvent.setup();
    const onPatch = vi.fn<StoryPatchFn>();
    const story = makeStory({
      id: 7,
      importance: "top",
      title: "Major compiler speedups",
      hook: "Build times drop by 40%.",
      summary: "The new linker parallelizes symbol resolution across cores.",
      why_it_matters: "Faster CI pipelines for every team.",
      tags: ["compilers", "perf"],
    });

    renderWithI18n(
      <StoryCard story={story} variant="top" rank={1} topicLabel="Software Development" onPatch={onPatch} />,
    );

    expect(screen.getByText("01")).toBeInTheDocument();
    const titleBtn = screen.getByRole("button", { name: "Major compiler speedups" });
    expect(titleBtn).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("button", { name: "Copy Markdown" })).not.toBeInTheDocument();

    await user.click(titleBtn);

    expect(titleBtn).toHaveAttribute("aria-expanded", "true");
    expect(onPatch).toHaveBeenCalledWith(story, { viewed: true }, { silent: true });
    expect(screen.getByText("The new linker parallelizes symbol resolution across cores.")).toBeInTheDocument();
    expect(screen.getByText("Faster CI pipelines for every team.")).toBeInTheDocument();
    expect(screen.getByText("#compilers")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy Markdown" })).toBeInTheDocument();
  });

  it("exposes direct Read, Dismiss, and Save buttons on collapsed brief cards", async () => {
    const user = userEvent.setup();
    const onPatch = vi.fn<StoryPatchFn>();
    const story = makeStory({ id: 9, importance: "brief", topic: "secu", title: "Critical patch released" });

    renderWithI18n(<StoryCard story={story} variant="brief" topicLabel="Security" onPatch={onPatch} />);

    await user.click(screen.getByRole("button", { name: "Read" }));
    expect(onPatch).toHaveBeenCalledWith(story, { read: true });

    await user.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(onPatch).toHaveBeenCalledWith(story, { dismissed: true });

    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(onPatch).toHaveBeenCalledWith(story, { saved: true });
  });

  it("renders Restore action and status tag on handled cards", async () => {
    const user = userEvent.setup();
    const onPatch = vi.fn<StoryPatchFn>();
    const dismissed = makeStory({ id: 10, dismissed_at: "2026-12-16T08:00:00Z", title: "Ignored story" });

    renderWithI18n(<StoryCard story={dismissed} variant="handled" onPatch={onPatch} />);

    expect(screen.getByText("Dismissed")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Restore" }));
    expect(onPatch).toHaveBeenCalledWith(dismissed, { dismissed: false });
  });

  it("hides Dismiss on search and memory cards and shows Top pick badge on top search stories", () => {
    const onPatch = vi.fn<StoryPatchFn>();
    const story = makeStory({ id: 11, importance: "top", title: "Top archived story" });

    const { rerender } = renderWithI18n(<StoryCard story={story} variant="search" onPatch={onPatch} />);
    expect(screen.getByText("Top pick")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Dismiss" })).not.toBeInTheDocument();

    rerender(<StoryCard story={story} variant="memory" onPatch={onPatch} />);
    expect(screen.queryByRole("button", { name: "Dismiss" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy Markdown" })).toBeInTheDocument();
  });
});
