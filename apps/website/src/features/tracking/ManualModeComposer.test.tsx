import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vite-plus/test";
import { ManualModeComposer } from "./ManualModeComposer.tsx";

it("submits an overnight range across the Prague spring clock change", () => {
  vi.useFakeTimers();
  try {
    vi.setSystemTime(new Date("2026-03-28T12:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="Europe/Prague" onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "23:30" } });
    fireEvent.change(screen.getByTestId("manual-stop-time"), { target: { value: "03:30" } });
    fireEvent.click(screen.getByTestId("manual-add-button"));
    expect(add).toHaveBeenCalledWith(new Date("2026-03-28T22:30Z"), new Date("2026-03-29T01:30Z"));
  } finally {
    vi.useRealTimers();
  }
});
