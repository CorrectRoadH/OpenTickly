/* @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import { MobileTimeEntryEditor } from "./MobileTimeEntryEditor.tsx";

const create = vi.fn();
const favorite = vi.fn();
const mockUseSession = vi.fn();
const mockUseUpdateTimeEntryMutation = vi.fn();
const mockUseDeleteTimeEntryMutation = vi.fn();
const mockUseProjectsQuery = vi.fn();
const mockUseTagsQuery = vi.fn();

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => key,
  }),
  initReactI18next: { type: "3rdParty", init: () => undefined },
}));

vi.mock("sonner", () => ({
  toast: { error: vi.fn() },
}));

vi.mock("../../app/i18n.ts", () => ({
  default: {
    language: "en",
    changeLanguage: vi.fn(),
  },
}));

vi.mock("../../shared/session/session-context.tsx", () => ({
  useSession: () => mockUseSession(),
}));

vi.mock("../../shared/query/web-shell.ts", () => ({
  useCreateTimeEntryMutation: () => ({ mutateAsync: create }),
  useCreateWorkspaceFavoriteMutation: () => ({ mutateAsync: favorite }),
  useUpdateTimeEntryMutation: () => mockUseUpdateTimeEntryMutation(),
  useDeleteTimeEntryMutation: () => mockUseDeleteTimeEntryMutation(),
  useProjectsQuery: (...args: unknown[]) => mockUseProjectsQuery(...args),
  useTagsQuery: (...args: unknown[]) => mockUseTagsQuery(...args),
  useTasksQuery: () => ({ data: { data: [] } }),
}));

vi.mock("../../shared/query/useUserPreferences.ts", () => ({
  useUserPreferences: () => ({ durationFormat: "improved" }),
}));

function makeEntry(
  overrides?: Partial<GithubComTogglTogglApiInternalModelsTimeEntry>,
): GithubComTogglTogglApiInternalModelsTimeEntry {
  return {
    id: 4242,
    workspace_id: 1,
    wid: 1,
    description: "existing description",
    start: "2026-03-30T10:00:00Z",
    stop: "2026-03-30T11:00:00Z",
    duration: 3600,
    billable: false,
    tag_ids: [],
    project_id: null,
    task_id: null,
    ...overrides,
  };
}

afterEach(cleanup);

describe("MobileTimeEntryEditor typed duration", () => {
  const updateMutateAsync = vi.fn(() => Promise.resolve());

  beforeEach(() => {
    vi.clearAllMocks();
    mockUseSession.mockReturnValue({
      currentWorkspace: { id: 1 },
      user: { timezone: "UTC" },
    });
    mockUseProjectsQuery.mockReturnValue({ data: [] });
    mockUseTagsQuery.mockReturnValue({ data: [] });
    mockUseUpdateTimeEntryMutation.mockReturnValue({
      mutateAsync: updateMutateAsync,
      isPending: false,
    });
    mockUseDeleteTimeEntryMutation.mockReturnValue({
      mutateAsync: vi.fn(() => Promise.resolve()),
      isPending: false,
    });
  });

  it("keeps start fixed and moves stop when a duration is typed and saved", () => {
    render(<MobileTimeEntryEditor entry={makeEntry()} onClose={vi.fn()} />);

    const input = screen.getByTestId("mobile-duration-input");
    fireEvent.focus(input);
    fireEvent.change(input, { target: { value: "1.2" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(input).toHaveValue("1:12:00");

    fireEvent.click(screen.getByRole("button", { name: "saveChanges" }));
    expect(updateMutateAsync).toHaveBeenCalledWith(
      expect.objectContaining({
        request: expect.objectContaining({
          start: "2026-03-30T10:00:00Z",
          stop: "2026-03-30T11:12:00.000Z",
        }),
      }),
    );
  });

  it("accepts 1h30 shorthand on blur and keeps invalid draft on Enter until fixed or blurred", () => {
    render(<MobileTimeEntryEditor entry={makeEntry()} onClose={vi.fn()} />);

    const input = screen.getByTestId("mobile-duration-input");
    fireEvent.focus(input);
    fireEvent.change(input, { target: { value: "oops" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(input).toHaveValue("oops");
    expect(input).toHaveAttribute("aria-invalid", "true");

    fireEvent.blur(input);
    expect(input).toHaveValue("1:00:00");
    expect(input).toHaveAttribute("aria-invalid", "false");

    fireEvent.focus(input);
    fireEvent.change(input, { target: { value: "1h30" } });
    fireEvent.blur(input);
    expect(input).toHaveValue("1:30:00");
  });

  it("keeps the duration read-only for a running entry", () => {
    render(
      <MobileTimeEntryEditor
        entry={makeEntry({ stop: undefined, duration: -1 })}
        onClose={vi.fn()}
      />,
    );

    expect(screen.queryByTestId("mobile-duration-input")).toBeNull();
  });
});
