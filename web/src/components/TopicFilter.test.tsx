import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { DEFAULT_TOPICS } from "../test/fixtures";
import { renderWithI18n } from "../test/render";
import { TopicFilter } from "./TopicFilter";

describe("TopicFilter", () => {
  it("renders All and topic pills with counts and notifies on selection", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn<(topic: string) => void>();

    renderWithI18n(
      <TopicFilter topics={DEFAULT_TOPICS} value="dev" counts={{ ia: 3, dev: 2, secu: 1 }} onChange={onChange} />,
    );

    const allBtn = screen.getByRole("button", { name: /All/ });
    const devBtn = screen.getByRole("button", { name: /Dev/ });
    const aiBtn = screen.getByRole("button", { name: /AI/ });

    expect(allBtn).toHaveTextContent("6");
    expect(devBtn).toHaveAttribute("aria-pressed", "true");
    expect(aiBtn).toHaveAttribute("aria-pressed", "false");

    await user.click(aiBtn);
    expect(onChange).toHaveBeenCalledWith("ia");

    await user.click(allBtn);
    expect(onChange).toHaveBeenCalledWith("");
  });
});
