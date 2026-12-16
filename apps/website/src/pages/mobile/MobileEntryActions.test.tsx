/* @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, afterEach, expect, it, vi } from "vite-plus/test";
import { MobileEntryActions } from "./MobileEntryActions.tsx";

const update = vi.fn();
const create = vi.fn();
vi.mock("../../app/i18n.ts", () => ({ default: { language: "en" } }));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("sonner", () => ({ toast: { error: vi.fn() } }));
vi.mock("../../shared/query/web-shell.ts", () => ({
  useCreateWorkspaceFavoriteMutation: () => ({}),
  useDeleteTimeEntryMutation: () => ({}),
  useUpdateTimeEntryMutation: () => ({ mutateAsync: update }),
  useCreateTimeEntryMutation: () => ({ mutateAsync: create }),
}));
function setup(seconds: number) {
  const close = vi.fn();
  render(
    <MobileEntryActions
      id={5}
      workspaceId={2}
      timezone="UTC"
      close={close}
      duplicate={vi.fn()}
      values={{
        description: "Design",
        projectName: null,
        projectColor: null,
        projectId: null,
        taskId: null,
        tagIds: [],
        billable: false,
        start: new Date(0).toISOString(),
        stop: new Date(seconds * 1000).toISOString(),
      }}
    />,
  );
  return { close };
}
it.each([-1, 0, 1])("does not allow splitting a %i second range", (seconds) => {
  setup(seconds);
  expect(screen.queryByText("splitEntry")).toBeNull();
});
beforeEach(() => {
  vi.clearAllMocks();
});
afterEach(() => {
  vi.unstubAllGlobals();
});
it("requires a connection before splitting", () => {
  vi.stubGlobal("navigator", { onLine: false });
  setup(120);
  expect(screen.getByText("splitEntry")).toBeDisabled();
  expect(screen.getByText("entrySplitOffline")).toBeVisible();
});
it("never shortens the source when creation fails", async () => {
  create.mockRejectedValueOnce(new Error("create failed"));
  setup(120);
  fireEvent.click(screen.getByText("splitEntry"));
  fireEvent.click(screen.getByText("confirmEntrySplit"));
  await waitFor(() => expect(screen.getByRole("alert")).toBeVisible());
  expect(update).not.toHaveBeenCalled();
});
it("warns of possible overlap and prevents resubmission if shortening fails", async () => {
  create.mockResolvedValueOnce({ id: 20 });
  update.mockRejectedValueOnce(new Error("update failed"));
  const { close } = setup(120);
  fireEvent.click(screen.getByText("splitEntry"));
  fireEvent.click(screen.getByText("confirmEntrySplit"));
  expect(await screen.findByRole("alert")).toHaveTextContent("entrySplitOverlap");
  expect(create).toHaveBeenCalledBefore(update);
  expect(screen.getByText("confirmEntrySplit")).toBeDisabled();
  fireEvent.click(screen.getByText("confirmEntrySplit"));
  expect(create).toHaveBeenCalledTimes(1);
  expect(close).not.toHaveBeenCalled();
});
