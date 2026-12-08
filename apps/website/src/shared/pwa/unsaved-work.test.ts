import { afterEach, describe, expect, it } from "vite-plus/test";

import { hasRunningTimer, hasUnsavedWork, setRunningTimerProbe } from "./unsaved-work.ts";

afterEach(() => {
  document.body.innerHTML = "";
  setRunningTimerProbe(() => false);
});

describe("hasUnsavedWork", () => {
  it("is false on an idle page", () => {
    document.body.innerHTML = "<button>Start</button>";
    expect(hasUnsavedWork()).toBe(false);
  });

  it("is true while a text field has focus", () => {
    document.body.innerHTML = '<input type="text" />';
    document.querySelector("input")!.focus();
    expect(hasUnsavedWork()).toBe(true);
  });

  it("ignores focus on a checkbox", () => {
    document.body.innerHTML = '<input type="checkbox" />';
    document.querySelector("input")!.focus();
    expect(hasUnsavedWork()).toBe(false);
  });

  it("is true while a dialog is open", () => {
    document.body.innerHTML = '<div role="dialog">Edit entry</div>';
    expect(hasUnsavedWork()).toBe(true);
  });
});

describe("hasRunningTimer", () => {
  it("reads the registered probe", () => {
    expect(hasRunningTimer()).toBe(false);
    setRunningTimerProbe(() => true);
    expect(hasRunningTimer()).toBe(true);
  });
});
