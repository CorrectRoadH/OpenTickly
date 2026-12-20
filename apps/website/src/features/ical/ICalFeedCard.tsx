import {
  AppButton,
  AppSurfaceState,
  Dialog,
  DialogBody,
  DialogFooter,
  DialogHeader,
  SurfaceCard,
} from "@opentickly/web-ui";
import { type ReactElement, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { WebApiError } from "../../shared/api/web-client.ts";
import {
  useResetICalFeedMutation,
  useToggleICalFeedMutation,
  useWorkspaceICalFeedQuery,
} from "../../shared/query/web-shell-ical.ts";

const inputClassName =
  "min-w-0 flex-1 rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-3 py-2 font-mono text-[13px] text-[var(--track-text)] focus:border-[var(--track-accent)] focus:outline-none";

/**
 * Per-user iCalendar feed of the user's own time entries in a workspace,
 * mirroring Toggl's "Calendar (iCal)" integration.
 */
export function ICalFeedCard({ workspaceId }: { workspaceId: number }): ReactElement {
  const { t } = useTranslation("integrations");
  const feedQuery = useWorkspaceICalFeedQuery(workspaceId);
  const toggleMutation = useToggleICalFeedMutation(workspaceId);
  const resetMutation = useResetICalFeedMutation(workspaceId);
  const [confirmingReset, setConfirmingReset] = useState(false);
  const urlInputId = useId();

  async function handleToggle(successMessage: string) {
    try {
      await toggleMutation.mutateAsync();
      toast.success(successMessage);
    } catch (error) {
      toast.error(error instanceof WebApiError ? error.userMessage : t("toast:unexpectedError"));
    }
  }

  async function handleReset() {
    try {
      await resetMutation.mutateAsync();
      toast.success(t("icalResetDone"));
      setConfirmingReset(false);
    } catch (error) {
      toast.error(error instanceof WebApiError ? error.userMessage : t("toast:unexpectedError"));
    }
  }

  async function handleCopy(url: string) {
    try {
      await navigator.clipboard.writeText(url);
      toast.success(t("icalCopied"));
    } catch {
      toast.error(t("icalCopyFailed"));
    }
  }

  if (feedQuery.isPending) {
    return <AppSurfaceState description="" title={t("icalTitle")} tone="loading" />;
  }
  if (feedQuery.isError) {
    return <AppSurfaceState description="" title={t("icalTitle")} tone="error" />;
  }

  const feed = feedQuery.data;
  const busy = toggleMutation.isPending || resetMutation.isPending;

  return (
    <SurfaceCard data-testid="ical-feed-card">
      <div className="space-y-4 p-6">
        <div>
          <h2 className="text-[14px] font-semibold text-[var(--track-text)]">{t("icalTitle")}</h2>
          <p className="mt-1 text-[12px] text-[var(--track-text-muted)]">{t("icalDescription")}</p>
        </div>

        {feed.enabled ? (
          <>
            <div className="flex flex-col gap-1">
              <label
                className="text-[12px] font-medium text-[var(--track-text-muted)]"
                htmlFor={urlInputId}
              >
                {t("icalUrlLabel")}
              </label>
              <div className="flex flex-wrap items-stretch gap-2">
                <input
                  className={inputClassName}
                  data-testid="ical-feed-url"
                  id={urlInputId}
                  onFocus={(event) => event.currentTarget.select()}
                  readOnly
                  type="text"
                  value={feed.url}
                />
                <AppButton
                  data-testid="ical-feed-copy"
                  onClick={() => void handleCopy(feed.url)}
                  size="sm"
                  type="button"
                >
                  {t("icalCopy")}
                </AppButton>
              </div>
            </div>
            <div className="flex flex-wrap gap-2">
              <AppButton
                data-testid="ical-feed-pause"
                disabled={busy}
                onClick={() => void handleToggle(t("icalPaused"))}
                size="sm"
                type="button"
                variant="secondary"
              >
                {t("icalPause")}
              </AppButton>
              <AppButton
                data-testid="ical-feed-reset"
                disabled={busy}
                onClick={() => setConfirmingReset(true)}
                size="sm"
                type="button"
                variant="ghost"
              >
                {t("icalReset")}
              </AppButton>
            </div>
          </>
        ) : (
          <AppButton
            data-testid="ical-feed-enable"
            disabled={busy}
            onClick={() => void handleToggle(t("icalEnabled"))}
            size="sm"
            type="button"
          >
            {t("icalEnable")}
          </AppButton>
        )}
      </div>

      {confirmingReset && (
        <Dialog onClose={() => setConfirmingReset(false)}>
          <DialogHeader onClose={() => setConfirmingReset(false)} title={t("icalResetTitle")} />
          <DialogBody>
            <p className="text-[var(--track-text-secondary)]">{t("icalResetConfirm")}</p>
          </DialogBody>
          <DialogFooter>
            <AppButton onClick={() => setConfirmingReset(false)} size="sm" variant="ghost">
              {t("cancel")}
            </AppButton>
            <AppButton
              danger
              data-testid="ical-feed-reset-confirm"
              disabled={resetMutation.isPending}
              onClick={() => void handleReset()}
              size="sm"
            >
              {t("icalReset")}
            </AppButton>
          </DialogFooter>
        </Dialog>
      )}
    </SurfaceCard>
  );
}
