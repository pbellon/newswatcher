import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithI18n } from "../test/render";
import { ToastProvider, useToast } from "./Toast";

function Harness({ onUndo }: { onUndo: () => void }) {
  const { notify } = useToast();
  return (
    <div>
      <button
        type="button"
        onClick={() =>
          notify("First triage toast", "info", {
            key: "triage",
            action: { label: "Undo", onClick: onUndo },
            duration: 2000,
          })
        }
      >
        Notify 1
      </button>
      <button type="button" onClick={() => notify("Replaced triage toast", "info", { key: "triage", duration: 2000 })}>
        Notify 2
      </button>
    </div>
  );
}

describe("ToastProvider", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("replaces toasts sharing a key, invokes action callbacks, and auto-dismisses", () => {
    vi.useFakeTimers();
    const onUndo = vi.fn<() => void>();

    renderWithI18n(
      <ToastProvider>
        <Harness onUndo={onUndo} />
      </ToastProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Notify 1" }));
    expect(screen.getByText("First triage toast")).toBeInTheDocument();

    // Same key replaces the previous toast.
    fireEvent.click(screen.getByRole("button", { name: "Notify 2" }));
    expect(screen.queryByText("First triage toast")).not.toBeInTheDocument();
    expect(screen.getByText("Replaced triage toast")).toBeInTheDocument();

    // Auto-dismisses after duration expires.
    act(() => {
      vi.advanceTimersByTime(2100);
    });
    expect(screen.queryByText("Replaced triage toast")).not.toBeInTheDocument();

    // Action button fires callback and dismisses immediately.
    fireEvent.click(screen.getByRole("button", { name: "Notify 1" }));
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    expect(onUndo).toHaveBeenCalledTimes(1);
    expect(screen.queryByText("First triage toast")).not.toBeInTheDocument();
  });
});
