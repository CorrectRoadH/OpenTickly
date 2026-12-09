import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { ManualModeComposer } from "./ManualModeComposer.tsx";

afterEach(() => {
  vi.useRealTimers();
});

function typeDuration(value: string, action: "Enter" | "blur") {
  const duration = screen.getByTestId("manual-duration");
  fireEvent.focus(duration);
  fireEvent.change(duration, { target: { value } });
  if (action === "Enter") {
    fireEvent.keyDown(duration, { key: "Enter" });
  } else {
    fireEvent.blur(duration);
  }
  return duration;
}

describe("ManualModeComposer", () => {
  it("submits an overnight range across the Prague spring clock change", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-03-28T12:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="Europe/Prague" onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "23:30" } });
    fireEvent.change(screen.getByTestId("manual-stop-time"), { target: { value: "03:30" } });
    fireEvent.click(screen.getByTestId("manual-add-button"));
    expect(add).toHaveBeenCalledWith(new Date("2026-03-28T22:30Z"), new Date("2026-03-29T01:30Z"));
  });

  it("ends at now and moves start back when neither start nor stop was edited", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-07T10:00:30Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="Europe/Amsterdam" onAddTimeEntry={add} />);

    typeDuration("25", "blur");

    expect(screen.getByTestId("manual-start-time")).toHaveValue("10:35");
    expect(screen.getByTestId("manual-stop-time")).toHaveValue("11:00");
    expect(screen.getByTestId("manual-duration")).toHaveValue("0:25:00");
    expect(add).not.toHaveBeenCalled();

    // Ends at current time on Enter even if the bar was opened earlier.
    vi.setSystemTime(new Date("2026-12-07T12:15:00Z"));
    typeDuration("1h30", "Enter");

    expect(add).toHaveBeenCalledWith(
      new Date("2026-12-07T10:45:00Z"),
      new Date("2026-12-07T12:15:00Z"),
    );
  });

  it("moves the start date back across midnight when ending at now", () => {
    vi.useFakeTimers();
    // 00:10 on 8 December in Amsterdam.
    vi.setSystemTime(new Date("2026-12-07T23:10:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="Europe/Amsterdam" onAddTimeEntry={add} />);

    typeDuration("25m", "blur");

    expect(screen.getByTestId("manual-start-time")).toHaveValue("23:45");
    expect(screen.getByTestId("manual-start-date-button")).toHaveTextContent("Dec 7, 2026");
    fireEvent.click(screen.getByTestId("manual-add-button"));
    expect(add).toHaveBeenCalledWith(
      new Date("2026-12-07T22:45:00Z"),
      new Date("2026-12-07T23:10:00Z"),
    );
  });

  it("keeps start fixed and moves stop forward when start was edited", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-03-10T12:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="UTC" onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "09:00" } });

    const duration = typeDuration("1.2", "Enter");

    expect(screen.getByTestId("manual-start-time")).toHaveValue("09:00");
    expect(screen.getByTestId("manual-stop-time")).toHaveValue("10:12");
    expect(duration).toHaveValue("1:12:00");
    expect(add).toHaveBeenCalledTimes(1);
    expect(add).toHaveBeenCalledWith(new Date("2026-03-10T09:00Z"), new Date("2026-03-10T10:12Z"));
  });

  it("rolls the stop date over when a start-anchored duration crosses midnight", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-03-10T12:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="UTC" onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "23:00" } });

    typeDuration("2h 30m", "blur");

    expect(add).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("manual-add-button"));
    expect(add).toHaveBeenCalledWith(new Date("2026-03-10T23:00Z"), new Date("2026-03-11T01:30Z"));
  });

  it("keeps stop fixed and moves start back when stop was edited", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-07T10:00:00Z"));
    const add = vi.fn();
    render(<ManualModeComposer timezone="UTC" onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "08:00" } });
    fireEvent.change(screen.getByTestId("manual-stop-time"), { target: { value: "09:00" } });

    typeDuration("1:25", "Enter");

    expect(screen.getByTestId("manual-start-time")).toHaveValue("07:35");
    expect(screen.getByTestId("manual-stop-time")).toHaveValue("09:00");
    expect(add).toHaveBeenCalledWith(
      new Date("2026-12-07T07:35:00Z"),
      new Date("2026-12-07T09:00:00Z"),
    );
  });

  it("keeps invalid draft on Enter and reverts with cleared error on blur or Escape", () => {
    const add = vi.fn();
    render(<ManualModeComposer timezone="UTC" onAddTimeEntry={add} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "09:00" } });
    fireEvent.change(screen.getByTestId("manual-stop-time"), { target: { value: "10:00" } });

    const duration = typeDuration("soon", "Enter");
    expect(duration).toHaveValue("soon");
    expect(duration).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByTestId("manual-start-time")).toHaveValue("09:00");
    expect(screen.getByTestId("manual-stop-time")).toHaveValue("10:00");
    expect(add).not.toHaveBeenCalled();

    fireEvent.blur(duration);
    expect(duration).toHaveValue("1:00:00");
    expect(duration).toHaveAttribute("aria-invalid", "false");

    typeDuration("nope", "Enter");
    expect(duration).toHaveValue("nope");
    expect(duration).toHaveAttribute("aria-invalid", "true");

    fireEvent.keyDown(duration, { key: "Escape" });
    expect(duration).toHaveValue("1:00:00");
    expect(duration).toHaveAttribute("aria-invalid", "false");
  });

  it("renders the duration in the requested durationFormat", () => {
    render(<ManualModeComposer durationFormat="decimal" timezone="UTC" onAddTimeEntry={vi.fn()} />);
    fireEvent.change(screen.getByTestId("manual-start-time"), { target: { value: "09:00" } });
    fireEvent.change(screen.getByTestId("manual-stop-time"), { target: { value: "10:30" } });

    expect(screen.getByTestId("manual-duration")).toHaveValue("1.50 h");
  });
});
