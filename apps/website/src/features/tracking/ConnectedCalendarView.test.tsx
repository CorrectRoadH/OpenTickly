import { fireEvent, render, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vite-plus/test";
import { ConnectedCalendarView } from "./ConnectedCalendarView.tsx";
import { WebApiError } from "../../shared/api/web-client.ts";

const { stop, toastError } = vi.hoisted(() => ({ stop: vi.fn(), toastError: vi.fn() }));
vi.mock("react-i18next", async (original) => ({
  ...(await original<typeof import("react-i18next")>()),
  useTranslation: () => ({ t: (key: string) => key }),
}));
vi.mock("sonner", async (original) => ({
  ...(await original<typeof import("sonner")>()),
  toast: { error: toastError },
}));
vi.mock("./CalendarView.tsx", () => ({
  CalendarView: ({ onStartEntry }: { onStartEntry: () => void }) => (
    <button onClick={onStartEntry}>Toggle timer</button>
  ),
}));
vi.mock("./useWorkspaceData.ts", () => ({
  useWorkspaceData: () => ({ workspaceId: 1, timezone: "UTC" }),
}));
vi.mock("./useTimeEntryViews.ts", () => ({
  useTimeEntryViews: () => ({ timeEntriesQuery: {}, visibleEntries: [] }),
}));
vi.mock("./useWeekNavigation.ts", () => ({
  useWeekNavigation: () => ({ selectedWeekDate: new Date(), weekDays: [], beginningOfWeek: 1 }),
}));
vi.mock("../../shared/query/useUserPreferences.ts", () => ({
  useUserPreferences: () => ({ timeofdayFormat: "24h" }),
}));
vi.mock("../../shared/query/web-shell.ts", () => ({
  useCurrentTimeEntryQuery: () => ({ data: { id: 5, workspace_id: 3 } }),
  useCreateTimeEntryMutation: () => ({}),
  useCreateWorkspaceFavoriteMutation: () => ({}),
  useDeleteTimeEntryMutation: () => ({}),
  useStartTimeEntryMutation: () => ({}),
  useStopTimeEntryMutation: () => ({ mutateAsync: stop }),
  useUpdateTimeEntryMutation: () => ({}),
}));

it("reports a failed calendar stop and allows retry", async () => {
  stop.mockRejectedValueOnce(new WebApiError("Stop request failed", 500, undefined));
  stop.mockResolvedValueOnce({});
  const view = render(
    <ConnectedCalendarView calendarHours="all" showAllEntries={false} onDeleteWithUndo={vi.fn()} />,
  );

  fireEvent.click(view.getByRole("button", { name: "Toggle timer" }));
  await waitFor(() => expect(toastError).toHaveBeenCalledOnce());
  expect(toastError).toHaveBeenCalledWith("failedToSaveTimeEntry");
  expect(stop).toHaveBeenCalledExactlyOnceWith({ timeEntryId: 5, workspaceId: 3 });

  fireEvent.click(view.getByRole("button", { name: "Toggle timer" }));
  expect(stop).toHaveBeenCalledTimes(2);
});
