import { fireEvent, render } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { describe, expect, it, vi } from "vite-plus/test";

import { CalendarView } from "./CalendarView.tsx";

describe("calendar slot selection lifecycle", () => {
  it("opens an imported duration-only entry from its calendar card", () => {
    const day = new Date(2026, 3, 13, 9);
    const entry = { id: 42, start: day.toISOString(), duration: 1800 };
    const onEditEntry = vi.fn();
    const client = new QueryClient();
    client.setQueryData(["web-preferences"], {});
    const view = render(
      <QueryClientProvider client={client}>
        <CalendarView entries={[entry]} weekDays={[day]} timezone="UTC" onEditEntry={onEditEntry} />
      </QueryClientProvider>,
    );
    fireEvent.click(view.getByTestId("calendar-entry-42"));
    expect(onEditEntry).toHaveBeenCalledWith(entry, expect.anything());
  });

  it("preserves the day column node when the start handler changes", () => {
    const props = {
      entries: [],
      timezone: "UTC",
      weekDays: [new Date()],
    };
    const oldStart = vi.fn();
    const newStart = vi.fn();
    const view = render(<CalendarView {...props} onStartEntry={oldStart} />);
    const column = view.container.querySelector(".rbc-day-slot");
    expect(column).not.toBeNull();
    view.rerender(<CalendarView {...props} onStartEntry={newStart} />);
    expect(view.container.querySelector(".rbc-day-slot")).toBe(column);
    fireEvent.click(view.getByTestId("current-time-indicator-play"));
    expect(oldStart).not.toHaveBeenCalled();
    expect(newStart).toHaveBeenCalledOnce();
  });
});
