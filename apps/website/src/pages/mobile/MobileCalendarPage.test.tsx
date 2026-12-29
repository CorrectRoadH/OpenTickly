/* @vitest-environment jsdom */
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vite-plus/test";
import { MobileCalendarPage } from "./MobileCalendarPage.tsx";

const entries = [
  {
    id: 7,
    workspace_id: 1,
    description: "Design",
    start: "2026-03-08T14:00:12Z",
    stop: "2026-03-08T15:00:12Z",
  },
];
const create = vi.fn();
const query = vi.fn();
vi.mock("../../app/i18n.ts", () => ({ default: { language: "en" } }));
vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));
vi.mock("../../shared/query/useUserPreferences.ts", () => ({
  useUserPreferences: () => ({ durationFormat: "improved", beginningOfWeek: 1 }),
}));
vi.mock("../../features/tracking/useWorkspaceData.ts", () => ({
  useWorkspaceData: () => ({ workspaceId: 1, timezone: "America/New_York" }),
}));
vi.mock("../../shared/query/web-shell.ts", () => ({
  useTimeEntriesQuery: (args: unknown) => {
    query(args);
    return { data: entries, isSuccess: true };
  },
  useCreateTimeEntryMutation: () => ({ mutateAsync: create }),
}));
vi.mock("./MobileTimeEntryEditor.tsx", () => ({
  MobileTimeEntryEditor: (props: unknown) => <output>{JSON.stringify(props)}</output>,
}));
beforeEach(() => {
  vi.useFakeTimers();
  // Synthetic pointer events do not create active pointers in jsdom.
  vi.spyOn(HTMLElement.prototype, "setPointerCapture").mockImplementation(() => {});
  vi.setSystemTime(new Date("2026-03-09T02:00Z"));
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});
function editor() {
  return JSON.parse(screen.getByRole("status").textContent!);
}
it("opens an unsaved workspace-time draft on tap", () => {
  render(<MobileCalendarPage />);
  fireEvent.click(screen.getByText("10:00"), { clientY: 0, detail: 1 });
  expect(create).not.toHaveBeenCalled();
  expect(editor()).toMatchObject({
    mode: "create",
    entry: { start: "2026-03-08T14:00:00.000Z", stop: "2026-03-08T14:30:00.000Z", duration: 1800 },
  });
});
it("opens on hold before release and cancels on scrolling", async () => {
  render(<MobileCalendarPage />);
  const slot = screen.getByText("10:00");
  fireEvent.pointerDown(slot, { isPrimary: true, clientY: 0, pointerId: 1, button: 0 });
  fireEvent.pointerMove(slot, { clientY: 40, pointerId: 1 });
  await act(async () => {
    vi.advanceTimersByTime(650);
  });
  expect(screen.queryByRole("status")).toBeNull();
  fireEvent.pointerCancel(slot, { pointerId: 1 });
  fireEvent.pointerDown(slot, { isPrimary: true, clientY: 0, pointerId: 2, button: 0 });
  await act(async () => {
    vi.advanceTimersByTime(650);
  });
  expect(editor().mode).toBe("create");
});
it("previews a drag without mutating the source or reopening it on click", () => {
  render(<MobileCalendarPage />);
  const block = screen.getByRole("button", { name: "editTimeEntry" });
  fireEvent.pointerDown(block, { isPrimary: true, clientY: 150, pointerId: 1, button: 0 });
  fireEvent.pointerMove(block, { clientY: 210, pointerId: 1 });
  fireEvent.pointerUp(block, { clientY: 210, pointerId: 1 });
  fireEvent.click(block, { detail: 1 });
  expect(editor()).toMatchObject({
    originalEntry: entries[0],
    entry: { id: 7, start: "2026-03-08T15:00:12.000Z", stop: "2026-03-08T16:00:12.000Z" },
  });
});

it("moves by keyboard and cancels an interrupted drag", () => {
  render(<MobileCalendarPage />);
  const block = screen.getByRole("button", { name: "editTimeEntry" });
  fireEvent.pointerDown(block, { isPrimary: true, clientY: 150, button: 0 });
  fireEvent.pointerMove(block, { clientY: 210 });
  expect(block.style.transform).toBe("translateY(60px)");
  fireEvent.pointerCancel(block);
  expect(block.style.transform).toBe("");
  expect(screen.queryByRole("status")).toBeNull();
  fireEvent.keyDown(block, { key: "ArrowUp" });
  expect(editor()).toMatchObject({
    originalEntry: entries[0],
    entry: { start: "2026-03-08T13:45:12.000Z", stop: "2026-03-08T14:45:12.000Z" },
  });
});

it("uses the workspace day for the strip and keyboard creation after a week change", () => {
  render(<MobileCalendarPage />);
  expect(screen.getByText("8").closest("button")?.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(screen.getByRole("button", { name: "nextWeek" }));
  expect(screen.getByText("15").closest("button")?.getAttribute("aria-pressed")).toBe("true");
  expect(screen.queryByRole("button", { name: "editTimeEntry" })).toBeNull();
  fireEvent.click(screen.getByText("10:00"), { detail: 0 });
  expect(editor()).toMatchObject({ mode: "create", entry: { start: "2026-03-15T14:00:00.000Z" } });
});

it("reuses a non-polling history query across past weeks", () => {
  render(<MobileCalendarPage />);
  expect(query).toHaveBeenCalledWith(expect.objectContaining({ refetchInterval: false }));
  const initial = query.mock.calls[0][0];
  fireEvent.click(screen.getByRole("button", { name: "previousWeek" }));
  expect(query).toHaveBeenLastCalledWith(initial);
});
