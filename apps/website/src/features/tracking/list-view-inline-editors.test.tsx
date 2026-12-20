/* @vitest-environment jsdom */

import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vite-plus/test";

import { InlineDescription, ListRowProjectPicker } from "./list-view-inline-editors.tsx";

describe("InlineDescription", () => {
  it("expands the editing input across available flex width instead of shrinking", () => {
    const onChange = vi.fn();
    render(
      <InlineDescription
        entry={{
          description:
            "TICKET-1234 Implement long description editing without horizontal scrolling",
          id: 10,
        }}
        isRunning={false}
        onChange={onChange}
      />,
    );

    fireEvent.click(screen.getByTestId("time-entry-description"));

    const input = screen.getByDisplayValue(
      "TICKET-1234 Implement long description editing without horizontal scrolling",
    );
    expect(input.className).toContain("flex-1");
    expect(input.className).toContain("min-w-0");
  });
});

describe("ListRowProjectPicker", () => {
  it("keeps its container non-shrinking next to an expanded description input", () => {
    const { container } = render(
      <ListRowProjectPicker
        entry={{ description: "Long task", id: 11 }}
        projects={[]}
        tasks={[]}
        workspaceName="Main"
      />,
    );

    const wrapper = container.firstElementChild;
    expect(wrapper?.className).toContain("shrink-0");
  });
});
