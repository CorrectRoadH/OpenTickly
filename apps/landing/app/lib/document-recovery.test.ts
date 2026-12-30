// @vitest-environment jsdom
import { docs } from "fumadocs-mdx/runtime/macro.browser";
import { act, Component, createElement, use, type ReactNode } from "react";
import { hydrateRoot } from "react-dom/client";
import { afterEach, expect, it, vi } from "vite-plus/test";
import { installStaleChunkRecovery, loadDocument } from "./client-runtime";

afterEach(() => {
  sessionStorage.clear();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

class Boundary extends Component<{ children: ReactNode }> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  render() {
    return this.state.failed ? createElement("main", null, "Request failed") : this.props.children;
  }
}

function failingPage(failure: Error) {
  const path = "en/self-hosting.mdx";
  const collection = docs({
    entries: {
      [path]: async () => {
        const event = new Event("vite:preloadError", { cancelable: true });
        window.dispatchEvent(Object.assign(event, { payload: failure }));
        if (!event.defaultPrevented) throw failure;
      },
    },
  }).client();
  return collection.getPage(path)!;
}

it("keeps prerendered docs visible during a chunk reload and surfaces a stalled reload", async () => {
  vi.useFakeTimers();
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const failure = new TypeError("Importing a module script failed.");
  const page = failingPage(failure);
  function Page() {
    use(loadDocument(page));
    return createElement(page.body);
  }
  const reload = vi.fn();
  const onCaughtError = vi.fn();
  const cleanup = installStaleChunkRecovery({ reload });
  const container = document.createElement("div");
  container.innerHTML = "<main>Self-hosting</main>";
  let root: ReturnType<typeof hydrateRoot> | undefined;
  try {
    await act(async () => {
      const tree = createElement(Boundary, { children: createElement(Page) });
      root = hydrateRoot(container, tree, { onCaughtError });
    });
    expect(reload).toHaveBeenCalledTimes(1);
    expect(container.textContent).toBe("Self-hosting");
    expect(onCaughtError).not.toHaveBeenCalled();

    await act(() => vi.advanceTimersByTimeAsync(9_999));
    expect(container.textContent).toBe("Self-hosting");
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(container.textContent).toBe("Request failed");
    expect(onCaughtError.mock.calls[0]?.[0]).toBe(failure);
  } finally {
    act(() => root?.unmount());
    cleanup();
  }
});

it("propagates an import error immediately when no reload was requested", async () => {
  vi.useFakeTimers();
  const failure = new TypeError("Importing a module script failed.");
  await expect(loadDocument(failingPage(failure))).rejects.toBe(failure);
  expect(vi.getTimerCount()).toBe(0);
});

it("only defers the exact import failure that requested a reload", async () => {
  vi.useFakeTimers();
  const reload = vi.fn();
  const cleanup = installStaleChunkRecovery({ reload });
  const failure = new TypeError("Importing a module script failed.");
  const page = failingPage(failure);
  const loading = loadDocument(page);
  try {
    expect(loadDocument(page)).toBe(loading);
    await expect(page.load()).rejects.toBe(failure);
    const other = new TypeError(failure.message);
    await expect(loadDocument(failingPage(other))).rejects.toBe(other);
    expect(reload).toHaveBeenCalledTimes(1);
  } finally {
    cleanup();
  }
  await expect(loading).rejects.toBe(failure);
  expect(vi.getTimerCount()).toBe(0);

  const uninstall = installStaleChunkRecovery({ reload });
  try {
    const repeated = new TypeError(failure.message);
    await expect(loadDocument(failingPage(repeated))).rejects.toBe(repeated);
    expect(reload).toHaveBeenCalledTimes(1);
  } finally {
    uninstall();
  }
});

it("reuses one successful MDX load across renders", async () => {
  const entry = vi.fn(async () => ({ default: () => null, toc: [] }));
  const page = docs({ entries: { "en/index.mdx": entry } })
    .client()
    .getPage("en/index.mdx")!;
  const loading = loadDocument(page);
  await expect(loading).resolves.toBe(await page.load());
  expect(loadDocument(page)).toBe(loading);
  expect(entry).toHaveBeenCalledTimes(1);
});
