import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";
import { describe, expect, it } from "vitest";
import { makeStory } from "../test/fixtures";
import { resetMockStore } from "../test/msw/handlers";
import { server } from "../test/msw/server";
import { renderApp } from "../test/render";

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

describe("ExplorePage integration", () => {
  it("keeps previous results visible in stale state during delayed filter changes without flashing skeleton", async () => {
    const user = userEvent.setup();
    const gate = deferred<void>();
    let delayTopFilter = false;

    server.use(
      http.get("/api/stories", async ({ request }) => {
        const url = new URL(request.url);
        if (delayTopFilter && url.searchParams.get("importance") === "top") {
          await gate.promise;
        }
        return undefined;
      }),
    );

    renderApp({ route: "/explore" });

    // Initial load resolves to date-grouped stories.
    expect(await screen.findByRole("heading", { name: "Wednesday, December 16, 2026" })).toBeInTheDocument();
    expect(screen.getByText("GitHub retires legacy direct npm publish tokens")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "View edition" })).toHaveAttribute("href", "/editions/2026-12-16");

    // Trigger a delayed filter switch: pill activates immediately and previous list stays mounted in StaleRegion.
    delayTopFilter = true;
    const topBtn = screen.getByRole("button", { name: "Top stories" });
    await user.click(topBtn);

    await waitFor(() => {
      expect(topBtn).toHaveAttribute("aria-pressed", "true");
      const region = screen.getByText("GitHub retires legacy direct npm publish tokens").closest("[data-stale]");
      expect(region).toHaveAttribute("data-stale", "true");
      expect(region).toHaveAttribute("aria-busy", "true");
    });
    expect(screen.queryByText("Searching archives…")).not.toBeInTheDocument();

    // Resolve delayed query -> updates to Top stories only.
    gate.resolve();
    await waitFor(() => {
      expect(screen.queryByText("GitHub retires legacy direct npm publish tokens")).not.toBeInTheDocument();
    });
    expect(screen.getByText("Frontier models face independent safety audits")).toBeInTheDocument();
  });

  it("supports infinite pagination with Load more and toggles Save optimistically", async () => {
    const user = userEvent.setup();
    const manyStories = Array.from({ length: 55 }, (_, i) =>
      makeStory({
        id: i + 1,
        rank: i + 1,
        title: `Archived story ${i + 1}`,
        edition_date: i < 30 ? "2026-12-16" : "2026-12-15",
      }),
    );
    resetMockStore({ stories: manyStories });

    renderApp({ route: "/explore" });

    expect(await screen.findByText("Archived story 1")).toBeInTheDocument();
    expect(screen.getByText("50 of 55")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByText("Archived story 55")).toBeInTheDocument();
    expect(screen.getByText("55 of 55")).toBeInTheDocument();

    const firstCard = screen.getAllByRole("article")[0];
    const saveBtn = within(firstCard).getByRole("button", { name: "Save" });
    expect(saveBtn).toHaveAttribute("aria-pressed", "false");
    await user.click(saveBtn);
    await waitFor(() => {
      expect(saveBtn).toHaveAttribute("aria-pressed", "true");
    });
  });
});
