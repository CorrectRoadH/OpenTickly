export type DraftTimes = { start?: string; stop?: string };
export type DraftDetails = DraftTimes & {
  projectId: number | null;
  taskId: number | null;
  tagIds: number[];
  billable: boolean;
};
export type StoredDraft = { description: string; details: DraftDetails; other: DraftTimes | null };
const prefix = "opentickly:mobile-draft:v1:";
const lifetime = 86400000;
function validId(id: number) {
  return Number.isSafeInteger(id) && id > 0;
}
function validTimes(value: DraftTimes) {
  return (
    typeof value === "object" &&
    value !== null &&
    !Array.isArray(value) &&
    (!value.stop || !!value.start) &&
    [value.start, value.stop].every(
      (time) =>
        time === undefined || (typeof time === "string" && Number.isFinite(Date.parse(time))),
    )
  );
}
function valid(draft: StoredDraft) {
  const d = draft.details;
  return (
    typeof draft.description === "string" &&
    validTimes(d) &&
    (draft.other === null || validTimes(draft.other)) &&
    (d.projectId === null || validId(d.projectId)) &&
    (d.taskId === null || (!!d.projectId && validId(d.taskId))) &&
    Array.isArray(d.tagIds) &&
    d.tagIds.every(validId) &&
    typeof d.billable === "boolean"
  );
}
export function readDraft(owner: string): StoredDraft | null {
  if (!owner) return null;
  try {
    const raw = localStorage.getItem(prefix + owner);
    if (!raw) return null;
    const { draft, expires } = JSON.parse(raw);
    if (
      Number.isFinite(expires) &&
      expires > Date.now() &&
      expires <= Date.now() + lifetime &&
      valid(draft)
    )
      return draft;
    localStorage.removeItem(prefix + owner);
  } catch {
    /* Private browsing or unreadable data. */
  }
  return null;
}
export function saveDraft(owner: string, draft: StoredDraft | null) {
  if (!owner) return;
  try {
    if (!draft) localStorage.removeItem(prefix + owner);
    else
      localStorage.setItem(
        prefix + owner,
        JSON.stringify({ draft, expires: Date.now() + lifetime }),
      );
  } catch {
    /* Keep editing in memory when storage is unavailable. */
  }
}
export function clearMobileDrafts() {
  try {
    for (const key of Object.keys(localStorage))
      if (key.startsWith(prefix)) localStorage.removeItem(key);
  } catch {
    /* Storage can be disabled. */
  }
}
