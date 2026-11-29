import { act, renderHook } from "@testing-library/react";
import { expect, it, vi } from "vite-plus/test";
import { useTimeEntryEditor } from "./useTimeEntryEditor.ts";

const { create } = vi.hoisted(() => ({ create: vi.fn() }));
vi.mock("../../shared/query/web-shell.ts", () => ({
  useCreateTimeEntryMutation: () => ({ mutateAsync: create }),
  useCreateProjectMutation: () => ({}),
  useCreateTagMutation: () => ({}),
  useCreateWorkspaceFavoriteMutation: () => ({}),
  useDeleteTimeEntryMutation: () => ({}),
  useStartTimeEntryMutation: () => ({}),
  useStopTimeEntryMutation: () => ({}),
  useUpdateTimeEntryMutation: () => ({}),
}));

it("saves the edited calendar range on the first create", async () => {
  const start = "2026-10-06T14:30:00.000Z";
  const stop = "2026-10-06T17:30:00.000Z";
  const { result } = renderHook(() =>
    useTimeEntryEditor({ start, stop: "2026-10-06T15:00:00.000Z", duration: 1800 }, true, vi.fn(), {
      currentWorkspaceId: 1,
      initialProjects: [],
      initialRecentEntries: [],
      initialTags: [],
      timezone: "UTC",
    }),
  );
  act(() => result.current.changeStopTime(new Date(stop)));
  await act(() => result.current.save());
  expect(create).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({ start, stop, duration: 10800 }),
  );
});
