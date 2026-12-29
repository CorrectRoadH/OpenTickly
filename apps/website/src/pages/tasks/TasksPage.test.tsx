import { captureException } from "@opentickly/monitoring/browser";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { toast } from "sonner";
import { beforeEach, expect, test, vi } from "vite-plus/test";

import { WebApiError } from "../../shared/api/web-client.ts";
import { TasksPage } from "./TasksPage.tsx";

const createTask = vi.fn();
vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));
vi.mock("sonner", () => ({ toast: { error: vi.fn() } }));
vi.mock("@opentickly/monitoring/browser", () => ({ captureException: vi.fn() }));
vi.mock("../projects/ProjectDetailLayout.tsx", () => ({
  ProjectDetailLayout: ({ children }: { children: ReactNode }) => children,
}));
vi.mock("../../shared/query/web-shell.ts", () => ({
  useTasksQuery: () => ({ data: [] }),
  useCreateTaskMutation: () => ({ mutateAsync: createTask, isPending: false }),
}));

beforeEach(() => {
  vi.clearAllMocks();
});

test("keeps a rejected task editable and closes the composer only after a successful retry", async () => {
  createTask
    .mockRejectedValueOnce(new WebApiError("request failed", 400, { message: "Bad Request" }))
    .mockResolvedValueOnce(undefined);
  render(<TasksPage projectId={123} workspaceId={456} />);
  fireEvent.click(screen.getByTestId("tasks-create-button"));
  const input = screen.getByLabelText("taskName");
  fireEvent.change(input, { target: { value: "Research" } });
  fireEvent.click(screen.getByRole("button", { name: "saveTask" }));
  await waitFor(() => expect(toast.error).toHaveBeenCalledWith("invalidTask"));
  expect(captureException).not.toHaveBeenCalled();
  expect(input).toHaveValue("Research");
  expect(screen.queryByText("taskCreated")).not.toBeInTheDocument();

  fireEvent.change(input, { target: { value: "Research 2" } });
  fireEvent.click(screen.getByRole("button", { name: "saveTask" }));
  expect(await screen.findByText("taskCreated")).toBeInTheDocument();
  expect(createTask).toHaveBeenLastCalledWith("Research 2");
  expect(screen.queryByTestId("tasks-create-form")).not.toBeInTheDocument();
});

test("reports server failures without displaying internal details or losing the draft", async () => {
  const failure = new WebApiError("request failed", 500, { message: "database error" });
  createTask.mockRejectedValueOnce(failure);
  render(<TasksPage projectId={123} workspaceId={456} />);
  fireEvent.click(screen.getByTestId("tasks-create-button"));
  const input = screen.getByLabelText("taskName");
  fireEvent.change(input, { target: { value: "Draft" } });
  fireEvent.click(screen.getByRole("button", { name: "saveTask" }));
  await waitFor(() => expect(captureException).toHaveBeenCalledWith(failure));
  expect(toast.error).toHaveBeenLastCalledWith("toast:unexpectedError");
  expect(input).toHaveValue("Draft");
});
