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

it("sets the stop time from a typed decimal duration", () => {
  vi.useFakeTimers();
  try {
    vi.setSystemTime(new Date("2026-03-10T12:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="UTC" onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "09:00" } });
    const duration = screen.getByTestId("manual-duration");
    fireEvent.focus(duration);
    fireEvent.change(duration, { target: { value: "1.2" } });
    fireEvent.keyDown(duration, { key: "Enter" });
    fireEvent.blur(duration);

    expect(screen.getByTestId("manual-stop-time")).toHaveValue("10:12");
    expect(duration).toHaveValue("1:12:00");
    fireEvent.click(screen.getByTestId("manual-add-button"));
    expect(add).toHaveBeenCalledWith(new Date("2026-03-10T09:00Z"), new Date("2026-03-10T10:12Z"));
  } finally {
    vi.useRealTimers();
  }
});

it("rolls the stop date over when the duration crosses midnight", () => {
  vi.useFakeTimers();
  try {
    vi.setSystemTime(new Date("2026-03-10T12:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="UTC" onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "23:00" } });
    const duration = screen.getByTestId("manual-duration");
    fireEvent.focus(duration);
    fireEvent.change(duration, { target: { value: "2h 30m" } });
    fireEvent.blur(duration);

    fireEvent.click(screen.getByTestId("manual-add-button"));
    expect(add).toHaveBeenCalledWith(new Date("2026-03-10T23:00Z"), new Date("2026-03-11T01:30Z"));
  } finally {
    vi.useRealTimers();
  }
});

it("keeps the previous duration and flags invalid input", () => {
  render(<ManualModeComposer timezone="UTC" onAddTimeEntry={vi.fn()} />);
  fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "09:00" } });
  fireEvent.change(screen.getByTestId("manual-stop-time"), { target: { value: "10:00" } });
  const duration = screen.getByTestId("manual-duration");
  fireEvent.focus(duration);
  fireEvent.change(duration, { target: { value: "soon" } });
  fireEvent.blur(duration);

  expect(screen.getByTestId("manual-stop-time")).toHaveValue("10:00");
  expect(duration).toHaveValue("1:00:00");
  expect(duration).toHaveAttribute("aria-invalid", "true");
});
