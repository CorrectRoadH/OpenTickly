/* @vitest-environment jsdom */

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { ProjectAddMemberDialog } from "./ProjectAddMemberDialog.tsx";

const mockUseProjectMembersQuery = vi.fn();
const mockUseWorkspaceUsersQuery = vi.fn();
const mockUseAddProjectMemberMutation = vi.fn();
const mockMutateAsync = vi.fn();

vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("../../shared/query/web-shell.ts", () => ({
  useAddProjectMemberMutation: (...args: unknown[]) => mockUseAddProjectMemberMutation(...args),
  useProjectMembersQuery: (...args: unknown[]) => mockUseProjectMembersQuery(...args),
  useWorkspaceUsersQuery: (...args: unknown[]) => mockUseWorkspaceUsersQuery(...args),
}));
vi.mock("../../shared/ui/ModalDialog.tsx", () => ({
  ModalDialog: ({
    children,
    footer,
    testId,
    title,
  }: {
    children: React.ReactNode;
    footer: React.ReactNode;
    testId: string;
    title: string;
  }) => (
    <div data-testid={testId}>
      <h2>{title}</h2>
      {children}
      {footer}
    </div>
  ),
}));

describe("ProjectAddMemberDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockMutateAsync.mockResolvedValue({});
    mockUseAddProjectMemberMutation.mockReturnValue({
      isPending: false,
      mutateAsync: mockMutateAsync,
    });
    mockUseProjectMembersQuery.mockReturnValue({
      data: [{ project_id: 5, user_id: 11 }],
      isError: false,
      isPending: false,
    });
    mockUseWorkspaceUsersQuery.mockReturnValue({
      data: [
        { id: 11, fullname: "Already assigned", is_active: true },
        { id: 12, fullname: "Available member", is_active: true },
        { id: 13, fullname: "Invited member", is_active: false },
      ],
      isError: false,
      isPending: false,
    });
  });

  it("offers only joined unassigned users and creates a project membership", async () => {
    render(
      <ProjectAddMemberDialog
        onClose={vi.fn()}
        projectId={5}
        projectName="Example"
        workspaceId={2}
      />,
    );

    expect(screen.getByText("Available member")).toBeTruthy();
    expect(screen.queryByText("Already assigned")).toBeNull();
    expect(screen.queryByText("Invited member")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "add" }));
    await waitFor(() => expect(mockMutateAsync).toHaveBeenCalledWith({ projectId: 5, userId: 12 }));
  });
});
