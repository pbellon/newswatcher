import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";
import { makeFrenchMeta } from "../test/fixtures";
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

describe("BriefingPage integration", () => {
  it("shows a loading skeleton first, then renders Top stories, To read, and In brief", async () => {
    const gate = deferred<void>();
    server.use(
      http.get("/api/editions/latest", async ({ request }) => {
        await gate.promise;
        // Let the request fall through to the real mock handler by returning via default store?
        // Instead serve explicitly after gate resolves.
        const url = new URL(request.url);
        expect(url.searchParams.get("domain")).toBe("tech");
        return undefined;
      }),
    );

    renderApp({ route: "/" });

    expect(await screen.findByText("Loading edition…")).toBeInTheDocument();
    gate.resolve();

    expect(await screen.findByRole("heading", { name: "Wednesday, December 16, 2026" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Top stories" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /To read/ })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /In brief/ })).toBeInTheDocument();
  });

  it("triages read and dismissed stories into HandledSection and supports Undo from the toast", async () => {
    const user = userEvent.setup();
    renderApp({ route: "/" });

    await screen.findByRole("heading", { name: "Top stories" });
    const topSection = screen.getByRole("region", { name: "Top stories" });
    const firstCard = within(topSection).getAllByRole("article")[0];

    await user.click(within(firstCard).getByRole("button", { name: "Read" }));

    // Story leaves Top stories and moves into the collapsed HandledSection.
    await waitFor(() => {
      expect(within(topSection).queryByText("Frontier models face independent safety audits")).not.toBeInTheDocument();
    });
    expect(screen.getByRole("button", { name: /Read or dismissed/ })).toHaveTextContent("1 read");

    // Undo toast restores the story to Top stories.
    const undoBtn = await screen.findByRole("button", { name: "Undo" });
    await user.click(undoBtn);

    expect(await within(topSection).findByText("Frontier models face independent safety audits")).toBeInTheDocument();

    // Direct Dismiss on collapsed In brief row works without expanding.
    const briefSection = screen.getByRole("region", { name: /In brief/ });
    const briefCard = within(briefSection).getAllByRole("article")[0];
    await user.click(within(briefCard).getByRole("button", { name: "Dismiss" }));

    await waitFor(() => {
      expect(screen.queryByRole("region", { name: /In brief/ })).not.toBeInTheDocument();
    });
    expect(screen.getByRole("button", { name: /Read or dismissed/ })).toHaveTextContent("1 dismissed");
  });

  it("marks the whole edition read, shows the completion state, and restores all stories", async () => {
    const user = userEvent.setup();
    renderApp({ route: "/" });

    await screen.findByRole("heading", { name: "Top stories" });
    await user.click(screen.getByRole("button", { name: "Mark all read" }));

    expect(await screen.findByRole("heading", { name: "All caught up for today" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Top stories" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Read or dismissed/ })).toHaveTextContent("4");

    await user.click(screen.getByRole("button", { name: "Restore all" }));
    expect(await screen.findByRole("heading", { name: "Top stories" })).toBeInTheDocument();
  });

  it("rolls back optimistic triage and shows a translated error toast on HTTP 500", async () => {
    const user = userEvent.setup();
    server.use(
      http.patch("/api/stories/:id/state", () =>
        HttpResponse.json({ code: "internal_error", error: "db write failed" }, { status: 500 }),
      ),
    );

    renderApp({ route: "/" });
    await screen.findByRole("heading", { name: "Top stories" });

    const topSection = screen.getByRole("region", { name: "Top stories" });
    const firstCard = within(topSection).getAllByRole("article")[0];
    await user.click(within(firstCard).getByRole("button", { name: "Read" }));

    expect(await screen.findByText(/Change reverted: Internal server error\./)).toBeInTheDocument();
    expect(within(topSection).getByText("Frontier models face independent safety audits")).toBeInTheDocument();
  });

  it("renders EmptyState instead of ErrorBoundary when latest edition returns 404", async () => {
    resetMockStore({ editions: [], stories: [] });

    renderApp({ route: "/" });

    expect(await screen.findByRole("heading", { name: "No editions yet" })).toBeInTheDocument();
    expect(screen.getByText("newswatcher run")).toBeInTheDocument();
  });

  it("catches HTTP 500 in QueryErrorBoundary and recovers when clicking Retry", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const user = userEvent.setup();
    let shouldFail = true;
    server.use(
      http.get("/api/editions/latest", () => {
        if (shouldFail) {
          return HttpResponse.json({ code: "internal_error", error: "boom" }, { status: 500 });
        }
        return undefined;
      }),
    );

    renderApp({ route: "/" });

    expect(await screen.findByRole("alert")).toHaveTextContent("Internal server error.");
    shouldFail = false;

    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByRole("heading", { name: "Top stories" })).toBeInTheDocument();
  });

  it("renders the entire Briefing in French when /api/meta configures language='fr'", async () => {
    resetMockStore({ meta: makeFrenchMeta() });

    renderApp({ route: "/" });

    expect(await screen.findByRole("heading", { name: "Mercredi 16 décembre 2026" })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe("fr");
    expect(screen.getByRole("heading", { name: "L'essentiel" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /À lire/ })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /En bref/ })).toBeInTheDocument();
  });
});
