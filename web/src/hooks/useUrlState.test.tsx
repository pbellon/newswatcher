import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useSearchInput, useUrlParams } from "./useUrlState";

function createWrapper(initialEntry: string) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return <MemoryRouter initialEntries={[initialEntry]}>{children}</MemoryRouter>;
  };
}

describe("useUrlParams and useSearchInput", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("reads, updates, deletes, and selectively clears URL parameters", () => {
    const { result } = renderHook(() => useUrlParams(), {
      wrapper: createWrapper("/explore?topic=ia&q=rust&tab=viewed"),
    });

    expect(result.current.get("topic")).toBe("ia");
    expect(result.current.get("missing")).toBe("");

    act(() => {
      result.current.set({ topic: "secu", q: "" });
    });
    expect(result.current.get("topic")).toBe("secu");
    expect(result.current.get("q")).toBe("");
    expect(result.current.get("tab")).toBe("viewed");

    act(() => {
      result.current.clear(["tab"]);
    });
    expect(result.current.get("topic")).toBe("");
    expect(result.current.get("tab")).toBe("viewed");
  });

  it("debounces input writes to URL and resynchronizes on external URL resets", () => {
    vi.useFakeTimers();

    const { result } = renderHook(
      () => {
        const url = useUrlParams();
        const qParam = url.get("q");
        const [qInput, setQInput] = useSearchInput(qParam, (value) => url.set({ q: value }), 200);
        return { qParam, qInput, setQInput, clear: url.clear };
      },
      { wrapper: createWrapper("/explore") },
    );

    act(() => {
      result.current.setQInput("  kubernetes  ");
    });

    // Immediate local input, URL not yet updated before debounce expires.
    expect(result.current.qInput).toBe("  kubernetes  ");
    expect(result.current.qParam).toBe("");

    act(() => {
      vi.advanceTimersByTime(200);
    });
    expect(result.current.qParam).toBe("kubernetes");

    // External URL reset resynchronizes the input state.
    act(() => {
      result.current.clear();
    });
    expect(result.current.qParam).toBe("");
    expect(result.current.qInput).toBe("");
  });
});
