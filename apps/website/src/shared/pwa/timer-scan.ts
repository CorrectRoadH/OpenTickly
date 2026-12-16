import { readTimerSearch, type StartParams } from "../url-state/timer-location.ts";

function validId(value: string) {
  return /^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value));
}
export function parseScan(text: string): StartParams | null {
  if (text.length > 4096) return null;
  let url: URL;
  try {
    url = new URL(text);
  } catch {
    return null;
  }
  if (
    url.origin !== location.origin ||
    url.username ||
    url.password ||
    url.hash ||
    !["/timer", "/timer/start"].includes(url.pathname)
  )
    return null;
  const p = url.searchParams;
  if ((p.has("desc") && p.has("description")) || (p.has("task_id") && !p.has("project_id")))
    return null;
  for (const [key, value] of p) {
    if (p.getAll(key).length !== 1) return null;
    switch (key) {
      case "description":
      case "desc":
        if (!value.trim()) return null;
        break;
      case "project_id":
      case "task_id":
        if (!validId(value)) return null;
        break;
      case "tag_ids":
        if (!value.split(",").every(validId)) return null;
        break;
      case "billable":
        if (value !== "true" && value !== "false") return null;
        break;
      default:
        return null;
    }
  }
  return readTimerSearch(url.search).start ?? null;
}
