/* @vitest-environment jsdom */

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { ProjectEditorDialog } from "./ProjectEditorDialog.tsx";

const mockUseSession = vi.fn();
const mockCreateProject = vi.fn();
const mockUpdateProject = vi.fn();

vi.mock("react-i18next", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-i18next")>()),
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("../../shared/session/session-context.tsx", () => ({
  useSession: () => mockUseSession(),
}));

vi.mock("../../shared/query/web-shell.ts", () => ({
  useClientsQuery: () => ({ data: [] }),
  useCreateClientMutation: () => ({ isPending: false, mutateAsync: vi.fn() }),
  useCreateProjectMutation: () => ({ isPending: false, mutateAsync: mockCreateProject }),
  useUpdateProjectMutation: () => ({ isPending: false, mutateAsync: mockUpdateProject }),
}));

vi.mock("../../shared/ui/ModalDialog.tsx", () => ({
  ModalDialog: ({ children, footer }: { children: ReactNode; footer: ReactNode }) => (
    <div>
      {children}
      {footer}
    </div>
  ),
}));

describe("ProjectEditorDialog workspace defaults", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseSession.mockReturnValue({
      currentWorkspace: {
        id: 1,
        projectsBillableByDefault: true,
        projectsPrivateByDefault: true,
      },
    });
    mockCreateProject.mockResolvedValue({ id: 42 });
  });

  it("starts a new project with the workspace privacy and billable defaults", async () => {
    render(<ProjectEditorDialog mode="create" onClose={vi.fn()} />);

    expect(
      screen.getByRole("switch", { name: "privacyPrivate" }).getAttribute("aria-checked"),
    ).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: /advancedOptions/ }));
    expect(screen.getByRole("switch", { name: "billable" }).getAttribute("aria-checked")).toBe(
      "true",
    );

    fireEvent.change(screen.getByRole("textbox", { name: "projectName" }), {
      target: { value: "New project" },
    });
    fireEvent.click(screen.getByRole("button", { name: "createProject" }));

    await waitFor(() =>
      expect(mockCreateProject).toHaveBeenCalledWith(
        expect.objectContaining({ name: "New project", isPrivate: true, billable: true }),
      ),
    );
  });

  it("preserves existing project values when editing", () => {
    render(
      <ProjectEditorDialog
        mode="edit"
        onClose={vi.fn()}
        project={{ id: 7, name: "Existing", is_private: false, billable: false }}
      />,
    );

    expect(screen.getByRole("switch", { name: "privacyPublic" }).getAttribute("aria-checked")).toBe(
      "false",
    );
    fireEvent.click(screen.getByRole("button", { name: /advancedOptions/ }));
    expect(screen.getByRole("switch", { name: "billable" }).getAttribute("aria-checked")).toBe(
      "false",
    );
  });

  it("allows explicit choices to override the workspace defaults", async () => {
    render(<ProjectEditorDialog mode="create" onClose={vi.fn()} />);

    fireEvent.click(screen.getByRole("switch", { name: "privacyPrivate" }));
    fireEvent.click(screen.getByRole("button", { name: /advancedOptions/ }));
    fireEvent.click(screen.getByRole("switch", { name: "billable" }));
    fireEvent.change(screen.getByRole("textbox", { name: "projectName" }), {
      target: { value: "Public non-billable project" },
    });
    fireEvent.click(screen.getByRole("button", { name: "createProject" }));

    await waitFor(() =>
      expect(mockCreateProject).toHaveBeenCalledWith(
        expect.objectContaining({ isPrivate: false, billable: false }),
      ),
    );
  });
});
