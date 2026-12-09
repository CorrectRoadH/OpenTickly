/* @vitest-environment jsdom */
import { toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { recoverFromStaleChunks, registerServiceWorker } from "./register-service-worker.ts";
import { setRunningTimerProbe } from "./unsaved-work.ts";

vi.mock("sonner", () => ({
  toast: vi.fn(),
}));

vi.mock("i18next", () => ({
  default: { t: (key: string) => key },
}));

type FakeWorker = {
  addEventListener: (type: string, listener: () => void) => void;
  dispatch: (type: string) => void;
  postMessage: ReturnType<typeof vi.fn>;
  state: ServiceWorkerState;
};

function makeFakeWorker(initialState: ServiceWorkerState = "installing"): FakeWorker {
  const listeners = new Map<string, Set<() => void>>();
  return {
    state: initialState,
    postMessage: vi.fn(),
    addEventListener(type, listener) {
      let set = listeners.get(type);
      if (!set) {
        set = new Set();
        listeners.set(type, set);
      }
      set.add(listener);
    },
    dispatch(type) {
      for (const listener of listeners.get(type) ?? []) listener();
    },
  };
}

function makeFakeSwContainer(controller: FakeWorker | null) {
  const listeners = new Map<string, Set<() => void>>();
  const onceListeners = new Map<string, Set<() => void>>();

  const container = {
    controller,
    register: vi.fn(),
    getRegistration: vi.fn(),
    addEventListener(type: string, listener: () => void, options?: { once?: boolean }) {
      const target = options?.once ? onceListeners : listeners;
      let set = target.get(type);
      if (!set) {
        set = new Set();
        target.set(type, set);
      }
      set.add(listener);
    },
    removeEventListener(type: string, listener: () => void) {
      listeners.get(type)?.delete(listener);
      onceListeners.get(type)?.delete(listener);
    },
    dispatch(type: string) {
      for (const listener of listeners.get(type) ?? []) listener();
      const once = onceListeners.get(type);
      if (once) {
        const snapshot = Array.from(once);
        once.clear();
        for (const listener of snapshot) listener();
      }
    },
  };
  return container;
}

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, "visibilityState", {
    configurable: true,
    value: state,
  });
}

describe("registerServiceWorker", () => {
  const cleanups: Array<() => void> = [];

  beforeEach(() => {
    vi.clearAllMocks();
    sessionStorage.clear();
    document.body.innerHTML = "";
    setVisibility("visible");
    setRunningTimerProbe(() => false);
  });

  afterEach(() => {
    while (cleanups.length > 0) cleanups.pop()?.();
    vi.unstubAllGlobals();
  });

  it("tracks an already-installing worker present when register() resolves", async () => {
    const controller = makeFakeWorker("activated");
    const installing = makeFakeWorker("installing");
    const registration = {
      installing,
      waiting: null as FakeWorker | null,
      update: vi.fn(async () => {}),
      addEventListener: vi.fn(),
    };
    const container = makeFakeSwContainer(controller);
    container.register.mockResolvedValue(registration);
    vi.stubGlobal("navigator", { serviceWorker: container });

    const reload = vi.fn();
    cleanups.push(registerServiceWorker("/sw.js", "/", { reload }));
    await Promise.resolve();

    // The already-installing worker finishes installing without a new updatefound event.
    installing.state = "installed";
    registration.waiting = installing;
    installing.dispatch("statechange");

    expect(toast).toHaveBeenCalledTimes(1);
    expect(reload).not.toHaveBeenCalled();
  });

  it("keeps updatePending on cross-tab controllerchange when asking user, then reloads on hide", async () => {
    const oldController = makeFakeWorker("activated");
    const newController = makeFakeWorker("activated");
    const registration = {
      installing: null,
      waiting: null,
      update: vi.fn(async () => {}),
      addEventListener: vi.fn(),
    };
    const container = makeFakeSwContainer(oldController);
    container.register.mockResolvedValue(registration);
    vi.stubGlobal("navigator", { serviceWorker: container });

    const reload = vi.fn();
    cleanups.push(registerServiceWorker("/sw.js", "/", { reload }));
    await Promise.resolve();

    // Another tab activated the new worker while this tab is visible.
    container.controller = newController;
    container.dispatch("controllerchange");

    expect(toast).toHaveBeenCalledTimes(1);
    expect(reload).not.toHaveBeenCalled();

    // Later the user switches away from this idle tab — it must auto-reload.
    setVisibility("hidden");
    document.dispatchEvent(new Event("visibilitychange"));

    expect(reload).toHaveBeenCalledTimes(1);
  });
});

describe("recoverFromStaleChunks", () => {
  const cleanups: Array<() => void> = [];

  beforeEach(() => {
    vi.clearAllMocks();
    sessionStorage.clear();
    document.body.innerHTML = "";
    setVisibility("visible");
  });

  afterEach(() => {
    while (cleanups.length > 0) cleanups.pop()?.();
    vi.unstubAllGlobals();
  });

  it("posts SKIP_WAITING to a waiting worker before reloading on stale chunk error", async () => {
    const waiting = makeFakeWorker("installed");
    const container = makeFakeSwContainer(makeFakeWorker("activated"));
    container.getRegistration.mockResolvedValue({ waiting });
    vi.stubGlobal("navigator", { serviceWorker: container });

    const reload = vi.fn();
    cleanups.push(recoverFromStaleChunks({ reload }));

    window.dispatchEvent(new Event("vite:preloadError", { cancelable: true }));

    await vi.waitFor(() =>
      expect(waiting.postMessage).toHaveBeenCalledWith({ type: "SKIP_WAITING" }),
    );
    expect(reload).not.toHaveBeenCalled();

    container.dispatch("controllerchange");
    await vi.waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
  });

  it("reloads directly when no waiting worker exists", async () => {
    const container = makeFakeSwContainer(makeFakeWorker("activated"));
    container.getRegistration.mockResolvedValue({ waiting: null });
    vi.stubGlobal("navigator", { serviceWorker: container });

    const reload = vi.fn();
    cleanups.push(recoverFromStaleChunks({ reload }));

    const event = new Event("vite:preloadError", { cancelable: true });
    window.dispatchEvent(event);

    expect(event.defaultPrevented).toBe(true);
    await vi.waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
  });

  it("prevents default and prompts instead of reloading during cooldown or unsaved work", () => {
    const container = makeFakeSwContainer(makeFakeWorker("activated"));
    container.getRegistration.mockResolvedValue({ waiting: null });
    vi.stubGlobal("navigator", { serviceWorker: container });

    sessionStorage.setItem("opentickly:chunk-reload-at", String(Date.now()));

    const reload = vi.fn();
    cleanups.push(recoverFromStaleChunks({ reload }));

    const event = new Event("vite:preloadError", { cancelable: true });
    window.dispatchEvent(event);

    expect(event.defaultPrevented).toBe(true);
    expect(toast).toHaveBeenCalledTimes(1);
    expect(reload).not.toHaveBeenCalled();
  });
});
