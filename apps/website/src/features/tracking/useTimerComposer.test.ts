import { act, renderHook } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vite-plus/test";
import { WebApiError } from "../../shared/api/web-client.ts";
import { useTimerComposer } from "./useTimerComposer.ts";
import { useTimerViewStore } from "./store/timer-view-store.ts";

const { current, start, stop, toastError } = vi.hoisted(() => ({
  current: vi.fn(),
  start: vi.fn(),
  stop: vi.fn(),
  toastError: vi.fn(),
}));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("sonner", () => ({ toast: { error: toastError } }));
vi.mock("./useWorkspaceData.ts", () => ({
  useWorkspaceData: () => ({ workspaceId: 1, setCurrentWorkspaceId: vi.fn() }),
}));
vi.mock("../../shared/query/web-shell.ts", () => ({
  useCurrentTimeEntryQuery: () => ({ data: current() }),
  useSearchTimeEntriesQuery: () => ({ data: undefined }),
  useStartTimeEntryMutation: () => ({ mutateAsync: start, isPending: false }),
  useStopTimeEntryMutation: () => ({ mutateAsync: stop, isPending: false }),
  useUpdateTimeEntryMutation: () => ({}),
  useUpdateWebSessionMutation: () => ({}),
}));
const entry = {
  id: 5,
  description: "Review",
  project_id: 2,
  task_id: 3,
  tag_ids: [4],
  billable: true,
};
beforeEach(() => {
  current.mockReset().mockReturnValue(null);
  start.mockReset().mockResolvedValue({});
  stop.mockReset().mockResolvedValue({});
  toastError.mockClear();
  useTimerViewStore.getState().clearDraft();
  useTimerViewStore.getState().setTimerInputMode("automatic");
});

it("reports a failed stop without rejecting the desktop action and lets the user retry", async () => {
  current.mockReturnValue({ ...entry, workspace_id: 3 });
  stop.mockRejectedValueOnce(new WebApiError("Stop request failed", 500, undefined));
  const { result } = renderHook(() => useTimerComposer());

  await act(async () => {
    await expect(result.current.handleTimerAction()).resolves.toBeUndefined();
  });
  expect(stop).toHaveBeenCalledExactlyOnceWith({ workspaceId: 3, timeEntryId: 5 });
  expect(toastError).toHaveBeenCalledExactlyOnceWith("failedToSaveTimeEntry");

  await act(() => result.current.handleTimerAction());
  expect(stop).toHaveBeenCalledTimes(2);
  expect(toastError).toHaveBeenCalledTimes(1);
});

it("reports a failed start and keeps the desktop draft available for retry", async () => {
  useTimerViewStore.getState().setDraftDescription("Review");
  start.mockRejectedValueOnce(new WebApiError("Start request failed", 500, undefined));
  const { result } = renderHook(() => useTimerComposer());

  await act(async () => {
    await expect(result.current.handleTimerAction()).resolves.toBeUndefined();
  });
  expect(toastError).toHaveBeenCalledExactlyOnceWith("failedToSaveTimeEntry");
  expect(useTimerViewStore.getState().draftDescription).toBe("Review");

  await act(() => result.current.handleTimerAction());
  expect(start).toHaveBeenCalledTimes(2);
  expect(useTimerViewStore.getState().draftDescription).toBe("");
});
it("starts a fresh timer with all recent entry metadata", async () => {
  const { result } = renderHook(() => useTimerComposer());
  await act(() => result.current.handleSuggestedEntry(entry));
  expect(start).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({
      description: "Review",
      projectId: 2,
      taskId: 3,
      tagIds: [4],
      billable: true,
      start: expect.any(String),
    }),
  );
});
it("prefills manual mode without starting a live timer", async () => {
  useTimerViewStore.getState().setTimerInputMode("manual");
  const { result } = renderHook(() => useTimerComposer());
  await act(() => result.current.handleSuggestedEntry(entry));
  expect(start).not.toHaveBeenCalled();
  expect(useTimerViewStore.getState()).toMatchObject({
    draftDescription: "Review",
    draftProjectId: 2,
    draftTaskId: 3,
    draftTagIds: [4],
    draftBillable: true,
  });
});

it("does not start twice while a suggestion request is pending", async () => {
  let complete!: () => void;
  const pending = new Promise<void>((resolve) => {
    complete = resolve;
  });
  start.mockReturnValue(pending);
  const { result } = renderHook(() => useTimerComposer());
  await act(async () => {
    const first = result.current.handleSuggestedEntry(entry);
    const second = result.current.handleSuggestedEntry(entry);
    complete();
    await Promise.all([first, second]);
  });
  expect(start).toHaveBeenCalledTimes(1);
});

it("retains the selected fields after failure and permits retry", async () => {
  start.mockRejectedValueOnce(new Error("Network failed"));
  const { result } = renderHook(() => useTimerComposer());
  await act(async () => {
    await expect(result.current.handleSuggestedEntry(entry)).rejects.toThrow("Network failed");
  });
  expect(useTimerViewStore.getState()).toMatchObject({
    draftDescription: "Review",
    draftProjectId: 2,
    draftTaskId: 3,
    draftTagIds: [4],
    draftBillable: true,
  });
  await act(() => result.current.handleSuggestedEntry(entry));
  expect(start).toHaveBeenCalledTimes(2);
});
