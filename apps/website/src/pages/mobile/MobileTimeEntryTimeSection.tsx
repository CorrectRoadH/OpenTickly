import { useState } from "react";
import { useTranslation } from "react-i18next";
import { MobileDraftTime } from "./MobileDraftTime.tsx";
import type { DraftDetails } from "./MobileTimerDraft.tsx";
import { formatClockDuration } from "../../features/tracking/overview-data.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import {
  applyTimeInputValue,
  getTimeZoneParts,
  toTimeInputValue,
} from "../../features/tracking/time-entry-editor-utils.ts";
import { MobileTimePicker } from "./MobileTimePicker.tsx";

export function MobileTimeEntryTimeSection(props: {
  details: DraftDetails;
  change: (details: DraftDetails) => void;
  duration: number;
  invalid: boolean;
  timezone: string;
  lastStop?: string;
}) {
  const { details, change, timezone, duration } = props;
  const { t } = useTranslation("mobile");
  const { durationFormat } = useUserPreferences();
  const [open, setOpen] = useState(false);
  if (details.stop) return <MobileDraftTime {...props} />;
  const start = new Date(details.start ?? Date.now());
  const parts = getTimeZoneParts(start, timezone);
  return (
    <div className="mt-4 flex items-center justify-between rounded-xl bg-[var(--track-panel)] p-3">
      {t("start")}
      <button
        type="button"
        aria-label={t("editStartTime")}
        data-testid="mobile-start-time-trigger"
        className="min-h-11 rounded-lg bg-[var(--track-surface)] px-3 tabular-nums"
        onClick={() => setOpen(true)}
      >
        {toTimeInputValue(start, timezone)}
      </button>
      <span>{formatClockDuration(Math.max(0, duration), durationFormat)}</span>
      {open ? (
        <MobileTimePicker
          hour={parts.hours}
          minute={parts.minutes}
          testId="mobile-time-picker"
          title={t("editStartTime")}
          onClose={() => setOpen(false)}
          onChange={(h, m) => {
            const next = applyTimeInputValue(
              start,
              [h, m].map((n) => String(n).padStart(2, "0")).join(":"),
              timezone,
            );
            if (next) change({ ...details, start: next.toISOString() });
          }}
        />
      ) : null}
    </div>
  );
}
