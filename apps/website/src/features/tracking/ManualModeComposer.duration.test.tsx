import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { ManualModeComposer } from "./ManualModeComposer.tsx";
import { formatClockDuration } from "./overview-data.ts";

const TIMEZONE = "Europe/Amsterdam";

function typeDuration(value: string, key: "Enter" | "blur") {
  const input = screen.getByTestId("manual-duration");
  fireEvent.focus(input);
  fireEvent.change(input, { target: { value } });
  if (key === "Enter") {
    fireEvent.keyDown(input, { key: "Enter" });
  } else {
    fireEvent.blur(input);
  }
}

describe("ManualModeComposer typed duration", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    // 11:00 in Amsterdam.
    vi.setSystemTime(new Date("2026-12-07T10:00:30Z"));
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("moves the start back from now on blur without submitting", () => {
    const add = vi.fn();
    render(<ManualModeComposer timezone={TIMEZONE} onAddTimeEntry={add} />);

    typeDuration("25", "blur");

    expect(screen.getByTestId("manual-start-time")).toHaveValue("10:35");
    expect(screen.getByTestId("manual-stop-time")).toHaveValue("11:00");
    expect(screen.getByTestId("manual-duration")).toHaveValue(formatClockDuration(25 * 60));
    expect(add).not.toHaveBeenCalled();
  });

  it("submits the entry on Enter with start = stop - duration", () => {
    const add = vi.fn();
    render(<ManualModeComposer timezone={TIMEZONE} onAddTimeEntry={add} />);

    typeDuration("1h30", "Enter");

    expect(add).toHaveBeenCalledWith(
      new Date("2026-12-07T08:30:00Z"),
      new Date("2026-12-07T10:00:00Z"),
    );
  });

  it("ends the entry now even when the bar was opened earlier", () => {
    const add = vi.fn();
    render(<ManualModeComposer timezone={TIMEZONE} onAddTimeEntry={add} />);

    vi.setSystemTime(new Date("2026-12-07T12:15:00Z"));
    typeDuration("10m", "Enter");

    expect(add).toHaveBeenCalledWith(
      new Date("2026-12-07T12:05:00Z"),
      new Date("2026-12-07T12:15:00Z"),
    );
  });

  it("keeps a stop time the user set by hand", () => {
    const add = vi.fn();
    render(<ManualModeComposer timezone={TIMEZONE} onAddTimeEntry={add} />);

    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "08:00" } });
    fireEvent.change(screen.getByTestId("manual-stop-time"), { target: { value: "09:00" } });
    typeDuration("1:25", "Enter");

    expect(add).toHaveBeenCalledWith(
      new Date("2026-12-07T06:35:00Z"),
      new Date("2026-12-07T08:00:00Z"),
    );
  });

  it("moves the start date back when the duration crosses midnight", () => {
    // 00:10 on 8 December in Amsterdam.
    vi.setSystemTime(new Date("2026-12-07T23:10:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone={TIMEZONE} onAddTimeEntry={add} />);

    typeDuration("25m", "blur");

    expect(screen.getByTestId("manual-start-time")).toHaveValue("23:45");
    expect(screen.getByTestId("manual-start-date-button")).toHaveTextContent("Dec 7, 2026");
    fireEvent.click(screen.getByTestId("manual-add-button"));
    expect(add).toHaveBeenCalledWith(
      new Date("2026-12-07T22:45:00Z"),
      new Date("2026-12-07T23:10:00Z"),
    );
  });

  it("marks invalid input and changes no times", () => {
    const add = vi.fn();
    render(<ManualModeComposer timezone={TIMEZONE} onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "10:00" } });

    typeDuration("abc", "Enter");

    const input = screen.getByTestId("manual-duration");
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveValue("abc");
    expect(screen.getByTestId("manual-start-time")).toHaveValue("10:00");
    expect(screen.getByTestId("manual-stop-time")).toHaveValue("11:00");
    expect(add).not.toHaveBeenCalled();

    fireEvent.blur(input);
    expect(input).toHaveAttribute("aria-invalid", "false");
    expect(input).toHaveValue(formatClockDuration(3600));
  });

  it("still shows the calculated duration when start or stop is edited by hand", () => {
    render(<ManualModeComposer timezone={TIMEZONE} onAddTimeEntry={vi.fn()} />);

    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "09:15" } });

    expect(screen.getByTestId("manual-duration")).toHaveValue(formatClockDuration(105 * 60));
  });
});
