/* @vitest-environment jsdom */
import { expect, test, afterEach, vi } from "vite-plus/test";
import { readDraft, saveDraft, clearMobileDrafts } from "./mobile-draft.ts";
import { parseScan } from "./timer-scan.ts";
const draft = {
  description: "Design",
  details: { projectId: 1, taskId: null, tagIds: [2], billable: true },
  other: null,
};
afterEach(() => {
  localStorage.clear();
  vi.restoreAllMocks();
});
test("draft isolation, expiry and sign out", () => {
  saveDraft("1:2", draft);
  expect(readDraft("1:2")).toEqual(draft);
  expect(readDraft("1:3")).toBeNull();
  expect(readDraft("2:2")).toBeNull();
  vi.spyOn(Date, "now").mockReturnValue(Date.now() + 86400001);
  expect(readDraft("1:2")).toBeNull();
  localStorage.setItem("else", "ok");
  saveDraft("2:3", draft);
  clearMobileDrafts();
  expect(localStorage.length).toBe(1);
  expect(localStorage.getItem("else")).toBe("ok");
});
test("corrupt and blocked storage never crash draft editing", () => {
  saveDraft("1:2", { ...draft, details: { ...draft.details, start: "bad" } });
  expect(readDraft("1:2")).toBeNull();
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw Error();
  });
  expect(() => saveDraft("1:2", draft)).not.toThrow();
});
test("only local, explicit and valid start links are accepted", () => {
  const url = location.origin + "/timer";
  expect(parseScan(url + "/start?desc=234")).toEqual({ description: "234" });
  expect(parseScan(url + "?project_id=3&task_id=2&tag_ids=1,4&billable=true")).toEqual({
    projectId: 3,
    taskId: 2,
    tagIds: [1, 4],
    billable: true,
  });
  for (const link of [
    "https://other.example/timer?description=a",
    "javascript:alert(1)",
    url + "?description=",
    url + "?desc=a&project_id=bad",
    url + "?desc=a&task_id=3",
    url + "?desc=a&tag_ids=1,-2",
    url + "?description=abc&next=https://other.example",
    url + "?desc=a&desc=b",
    url + "/other?desc=a",
  ])
    expect(parseScan(link)).toBeNull();
});
