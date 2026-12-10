/* @vitest-environment jsdom */
import { beforeEach, describe, expect, it } from "vite-plus/test";

import {
  buildLoginRedirectSearch,
  clearPendingReturnPath,
  readPendingReturnPath,
  rememberPendingReturnPath,
  sanitizeReturnPath,
} from "./return-path.ts";

describe("sanitizeReturnPath", () => {
  it.each([
    ["/oauth/consent?request=abc", "/oauth/consent?request=abc"],
    ["/profile#connected-apps", "/profile#connected-apps"],
    [" /timer ", "/timer"],
  ])("accepts the same-site path %j", (raw, expected) => {
    expect(sanitizeReturnPath(raw)).toBe(expected);
  });

  it.each([
    "https://evil.example/oauth/consent",
    "//evil.example/path",
    "/\\evil.example",
    "/\t/evil.example",
    "javascript:alert(1)",
    "oauth/consent",
    "",
    "/login",
    "/login/sso?redirect=/x",
    undefined,
    42,
  ])("rejects %j", (raw) => {
    expect(sanitizeReturnPath(raw)).toBeUndefined();
  });

  it("builds login search only for safe paths", () => {
    expect(buildLoginRedirectSearch("/oauth/consent?request=a")).toEqual({
      redirect: "/oauth/consent?request=a",
    });
    expect(buildLoginRedirectSearch("//evil.example")).toEqual({});
  });
});

describe("pending return path (SSO hop)", () => {
  beforeEach(() => window.sessionStorage.clear());

  it("reads without side effects until cleared", () => {
    rememberPendingReturnPath("/oauth/consent?request=a", 1_000);
    expect(readPendingReturnPath(2_000)).toBe("/oauth/consent?request=a");
    expect(readPendingReturnPath(2_000)).toBe("/oauth/consent?request=a");
    clearPendingReturnPath();
    expect(readPendingReturnPath(2_000)).toBeUndefined();
  });

  it("expires after ten minutes", () => {
    rememberPendingReturnPath("/oauth/consent?request=a", 0);
    expect(readPendingReturnPath(10 * 60 * 1000 + 1)).toBeUndefined();
  });

  it("never stores an unsafe path", () => {
    rememberPendingReturnPath("https://evil.example", 0);
    expect(readPendingReturnPath(1)).toBeUndefined();
  });
});
