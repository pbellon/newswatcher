import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";
import { makeRun } from "../test/fixtures";
import { getMockStore } from "../test/msw/handlers";
import { server } from "../test/msw/server";
import { renderApp } from "../test/render";

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

describe("RunsPage integration", () => {
  it("renders latest run overview, expands error details in the history table, and refetches in stale state on Refresh", async () => {
    const user = userEvent.setup();
    renderApp({ route: "/runs" });

    expect(await screen.findByRole("heading", { name: "Latest run" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /History/ })).toHaveTextContent("2");

    // Expand error details on the partial historical run.
    const errorToggle = screen.getByRole("button", { name: "Error" });
    await user.click(errorToggle);
    expect(screen.getByText("topic secu timed out after 120s")).toBeInTheDocument();

    // Delay the refresh response to verify StaleRegion stays mounted without skeleton flash.
    const gate = deferred<void>();
    server.use(
      http.get("/api/runs", async () => {
        await gate.promise;
        return HttpResponse.json({
          runs: [makeRun({ id: 3, started_at: "2026-12-17T07:00:00Z", stories_created: 21 }), ...getMockStore().runs],
        });
      }),
    );

    await user.click(screen.getByRole("button", { name: "Refresh" }));

    await waitFor(() => {
      const region = screen.getByRole("heading", { name: "Latest run" }).closest("[data-stale]");
      expect(region).toHaveAttribute("data-stale", "true");
      expect(region).toHaveAttribute("aria-busy", "true");
    });
    expect(screen.queryByText("Loading runs…")).not.toBeInTheDocument();

    gate.resolve();
    await waitFor(() => {
      expect(screen.getByRole("heading", { name: /History/ })).toHaveTextContent("3");
    });
  });
});
