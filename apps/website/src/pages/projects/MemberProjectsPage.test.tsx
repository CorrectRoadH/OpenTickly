/* @vitest-environment jsdom */

import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { MemberProjectsPage } from "./MemberProjectsPage.tsx";

let onlyAdminsMayCreateProjects = true;
const mockUseProjectsQuery = vi.fn();

vi.mock("react-i18next", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-i18next")>()),
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("../../shared/session/session-context.tsx", () => ({
  useSession: () => ({ currentWorkspace: { id: 1, onlyAdminsMayCreateProjects } }),
}));

vi.mock("../../shared/query/web-shell.ts", () => ({
  useClientsQuery: () => ({ data: [] }),
  useCreateClientMutation: () => ({}),
  useCreateProjectMutation: () => ({}),
  useUpdateProjectMutation: () => ({}),
  useProjectsQuery: (...args: unknown[]) => mockUseProjectsQuery(...args),
}));

describe("MemberProjectsPage", () => {
  beforeEach(() => {
    onlyAdminsMayCreateProjects = true;
    mockUseProjectsQuery.mockReturnValue({
      data: [
        { id: 1, name: "Team Communication", active: true, is_private: false, billable: false },
        { id: 2, name: "Sick Leave", active: true, is_private: true, billable: false },
      ],
      isPending: false,
      isError: false,
    });
  });

  it("uses the project directory layout with read-only controls", () => {
    render(<MemberProjectsPage statusFilter="default" />);

    expect(screen.getByText("project")).toBeTruthy();
    expect(screen.getByText("billableStatus")).toBeTruthy();
    expect(screen.getByTestId("projects-filter-name")).toBeTruthy();
    expect(screen.getAllByTestId(/^project-row-/)).toHaveLength(2);
    expect(screen.queryByTestId("projects-create-button")).toBeNull();
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(screen.queryByRole("button", { name: /team/i })).toBeNull();
  });

  it("opens the create dialog when members may create projects", () => {
    onlyAdminsMayCreateProjects = false;
    render(<MemberProjectsPage statusFilter="default" />);
    fireEvent.click(screen.getByTestId("projects-create-button"));
    expect(screen.getByTestId("project-editor-dialog")).toBeTruthy();
    expect(screen.getByText("createNewProject")).toBeTruthy();
    expect(screen.queryByText("editProject")).toBeNull();
  });

  it("filters only the projects returned by the member API", () => {
    render(<MemberProjectsPage statusFilter="default" />);

    fireEvent.change(screen.getByTestId("projects-filter-name"), {
      target: { value: "Sick" },
    });

    expect(screen.getAllByTestId(/^project-row-/)).toHaveLength(1);
    expect(screen.getByText("Sick Leave")).toBeTruthy();
    expect(screen.queryByText("Team Communication")).toBeNull();
  });
});
