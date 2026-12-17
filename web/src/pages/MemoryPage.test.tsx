import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { makeStory } from "../test/fixtures";
import { resetMockStore } from "../test/msw/handlers";
import { renderApp } from "../test/render";

describe("MemoryPage integration", () => {
  it("shows Saved and Viewed tabs with counts, preserves expanded card state via Activity, and updates counts on unsave", async () => {
    const user = userEvent.setup();
    resetMockStore({
      stories: [
        makeStory({
          id: 1,
          title: "Saved architecture deep dive",
          saved_at: "2026-12-16T08:00:00Z",
          summary: "Full saved deep dive body.",
        }),
        makeStory({
          id: 2,
          title: "Recently viewed release note",
          last_viewed_at: "2026-12-16T09:00:00Z",
          first_viewed_at: "2026-12-16T09:00:00Z",
        }),
      ],
    });

    renderApp({ route: "/memory" });

    const savedTab = await screen.findByRole("tab", { name: /Saved/ });
    const viewedTab = screen.getByRole("tab", { name: /Viewed/ });
    await waitFor(() => {
      expect(savedTab).toHaveTextContent("1");
      expect(viewedTab).toHaveTextContent("1");
    });

    // Expand the saved card.
    const savedPanel = screen.getByRole("tabpanel", { name: /Saved/ });
    const titleBtn = await within(savedPanel).findByRole("button", { name: "Saved architecture deep dive" });
    await user.click(titleBtn);
    expect(titleBtn).toHaveAttribute("aria-expanded", "true");

    // Switch to Viewed tab and verify its story renders.
    await user.click(viewedTab);
    expect(await screen.findByText("Recently viewed release note")).toBeVisible();

    // Switch back to Saved tab -> Activity kept the card expanded.
    await user.click(savedTab);
    expect(within(savedPanel).getByRole("button", { name: "Saved architecture deep dive" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );

    // Unsave the card -> Saved tab count drops to 0 and list refreshes to the empty state.
    await user.click(within(savedPanel).getByRole("button", { name: "Save" }));
    await waitFor(() => {
      expect(savedTab).toHaveTextContent("0");
      expect(within(savedPanel).getByRole("heading", { name: "Nothing saved yet" })).toBeInTheDocument();
    });
  });
});
