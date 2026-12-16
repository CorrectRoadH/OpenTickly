import { useEffect, useRef, useState } from "react";
import {
  readDraft,
  saveDraft,
  type DraftDetails,
  type DraftTimes,
} from "../../shared/pwa/mobile-draft.ts";
export const empty: DraftDetails = { projectId: null, taskId: null, tagIds: [], billable: false };
export function useMobileDraft(owner: string) {
  const [initial] = useState(() => readDraft(owner));
  const [description, setDescription] = useState(initial?.description ?? "");
  const [details, setDetails] = useState(initial?.details ?? empty);
  const otherTimes = useRef<DraftTimes | null>(initial?.other ?? null);
  const previous = useRef({ description, details });
  const dirty = !!(
    description ||
    details.start ||
    details.stop ||
    details.projectId ||
    details.tagIds.length ||
    details.billable
  );
  useEffect(() => {
    if (previous.current.description === description && previous.current.details === details)
      return;
    previous.current = { description, details };
    saveDraft(
      owner,
      dirty || otherTimes.current?.start
        ? { description, details, other: otherTimes.current }
        : null,
    );
  }, [owner, description, details, dirty]);
  function reset() {
    saveDraft(owner, null);
    otherTimes.current = null;
    setDescription("");
    setDetails(empty);
  }
  function switchMode() {
    const now = Math.floor(Date.now() / 60000) * 60000;
    const next = otherTimes.current ?? {
      start: new Date(now - 1800000).toISOString(),
      stop: new Date(now).toISOString(),
    };
    otherTimes.current = { start: details.start, stop: details.stop };
    setDetails({ ...details, start: next.start, stop: next.stop });
  }
  return { description, setDescription, details, setDetails, reset, switchMode, dirty };
}
