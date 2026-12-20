import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { ICalFeedCard } from "./ICalFeedCard.tsx";

const api = vi.hoisted(() => ({ getWorkspace: vi.fn(), reset: vi.fn(), toggle: vi.fn() }));
vi.mock("../../shared/api/public/track/index.ts", async (original) => ({
  ...(await original<typeof import("../../shared/api/public/track/index.ts")>()),
  getWorkspace: api.getWorkspace,
  postWorkspaceIcalReset: api.reset,
  postWorkspaceIcalToggle: api.toggle,
}));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn() }));
vi.mock("sonner", () => ({ toast: toastMock }));

const feedPath = "/api/v9/ical/workspace_user/token-1";
const writeText = vi.fn();
let feed: { ical_enabled: boolean; ical_url: string };
let client: QueryClient;

function renderCard() {
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <ICalFeedCard workspaceId={42} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  feed = { ical_enabled: false, ical_url: "" };
  api.getWorkspace.mockImplementation(async () => ({ data: { id: 42, ...feed } }));
  api.toggle.mockImplementation(async () => {
    feed = feed.ical_enabled
      ? { ical_enabled: false, ical_url: "" }
      : { ical_enabled: true, ical_url: feedPath };
    return { data: feed.ical_url };
  });
  api.reset.mockImplementation(async () => {
    feed = { ical_enabled: true, ical_url: "/api/v9/ical/workspace_user/token-2" };
    return { data: feed.ical_url };
  });
  writeText.mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
});

afterEach(() => client?.clear());

describe("ICalFeedCard", () => {
  it("offers to enable the feed when it is off and shows the URL once toggled on", async () => {
    renderCard();

    fireEvent.click(await screen.findByTestId("ical-feed-enable"));

    await waitFor(() => expect(api.toggle).toHaveBeenCalledWith({ path: { workspace_id: 42 } }));
    const expectedUrl = `${window.location.origin}${feedPath}`;
    expect(await screen.findByTestId("ical-feed-url")).toHaveValue(expectedUrl);
    expect(screen.queryByTestId("ical-feed-enable")).toBeNull();
  });

  it("shows and copies the absolute URL resolved from a root-relative ical_url", async () => {
    feed = { ical_enabled: true, ical_url: feedPath };
    renderCard();

    const expectedUrl = `${window.location.origin}${feedPath}`;
    expect(await screen.findByTestId("ical-feed-url")).toHaveValue(expectedUrl);

    fireEvent.click(screen.getByTestId("ical-feed-copy"));

    await waitFor(() => expect(writeText).toHaveBeenCalledWith(expectedUrl));
  });

  it("reports a failure that is not an API error instead of swallowing it", async () => {
    api.toggle.mockRejectedValue(new TypeError("Failed to fetch"));
    renderCard();

    fireEvent.click(await screen.findByTestId("ical-feed-enable"));

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith("toast:unexpectedError"));
    expect(toastMock.success).not.toHaveBeenCalled();
  });

  it("only resets the URL after the user confirms", async () => {
    feed = { ical_enabled: true, ical_url: feedPath };
    renderCard();

    fireEvent.click(await screen.findByTestId("ical-feed-reset"));

    expect(screen.getByRole("dialog")).toBeVisible();
    expect(api.reset).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("ical-feed-reset-confirm"));

    await waitFor(() => expect(api.reset).toHaveBeenCalledWith({ path: { workspace_id: 42 } }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByTestId("ical-feed-url")).toHaveValue(
      `${window.location.origin}/api/v9/ical/workspace_user/token-2`,
    );
  });
});
