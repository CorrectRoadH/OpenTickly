import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vite-plus/test";
import { SplitTimeEntryDialog } from "./SplitTimeEntryDialog.tsx";

it.each([4, 5, 6])("offers a five-minute split only inside a %i-minute entry", (minutes) => {
  const confirm = vi.fn();
  const start = Date.parse("2026-11-28T12:00Z");
  render(
    <SplitTimeEntryDialog
      start={new Date(start).toISOString()}
      stop={new Date(start + minutes * 60000).toISOString()}
      onConfirm={confirm}
      onCancel={vi.fn()}
    />,
  );
  const button = screen.getByTestId("split-confirm-button");
  fireEvent.click(button);
  if (minutes <= 5) {
    expect(button).toBeDisabled();
    expect(confirm).not.toHaveBeenCalled();
  } else {
    expect(confirm).toHaveBeenCalledWith(start + 300000);
  }
});
