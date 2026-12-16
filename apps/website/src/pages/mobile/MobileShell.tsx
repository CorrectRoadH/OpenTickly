import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { type ReactElement, useEffect, useState } from "react";

import { resolveEntryDurationSeconds } from "../../features/tracking/overview-data.ts";
import { useVisualViewportFrame } from "../../shared/hooks/visual-viewport.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import { useCurrentTimeEntryQuery } from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import {
  CalendarIcon,
  ProfileIcon,
  ReportsIcon,
  SettingsIcon,
  TimerIcon,
} from "../../shared/ui/icons.tsx";
import { MobileTimerComposer } from "./MobileTimerComposer.tsx";
import { OfflineBanner } from "./OfflineBanner.tsx";
import { PwaInstallBanner } from "./PwaInstallBanner.tsx";

export function MobileShell(): ReactElement {
  const { t } = useTranslation("mobile");
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  const TABS = [
    { path: "/m/timer", label: t("timer"), Icon: TimerIcon },
    { path: "/m/calendar", label: t("calendar"), Icon: CalendarIcon },
    { path: "/m/report", label: t("report"), Icon: ReportsIcon },
    { path: "/m/me", label: t("me"), Icon: ProfileIcon },
  ];
  const [draftOpen, setDraftOpen] = useState(false);
  const session = useSession();
  const currentTimeEntryQuery = useCurrentTimeEntryQuery();
  const runningEntry = currentTimeEntryQuery.data;
  const { showTimeInTitle } = useUserPreferences();
  useVisualViewportFrame();

  // Update document.title every second when a timer is running (no re-render).
  useEffect(() => {
    if (!runningEntry || !showTimeInTitle) {
      document.title = "OpenTickly";
      return;
    }
    function updateTitle() {
      const seconds = resolveEntryDurationSeconds(runningEntry!, Date.now());
      const h = Math.floor(seconds / 3600);
      const m = String(Math.floor((seconds % 3600) / 60)).padStart(2, "0");
      const s = String(seconds % 60).padStart(2, "0");
      document.title = `${h}:${m}:${s} \u00B7 OpenTickly`;
    }
    updateTitle();
    const id = setInterval(updateTitle, 1000);
    return () => {
      clearInterval(id);
      document.title = "OpenTickly";
    };
  }, [runningEntry, showTimeInTitle]);

  return (
    <div
      className="visual-viewport-frame safe-area-x flex flex-col bg-[var(--track-surface)] text-[var(--track-text)]"
      data-testid="app-shell"
      style={{ paddingTop: "env(safe-area-inset-top)" }}
    >
      <div className="contents" inert={draftOpen}>
        <OfflineBanner />
        <PwaInstallBanner />
        <header className="flex shrink-0 items-center justify-between px-4 py-1 keyboard-open:hidden [@media(max-height:480px)]:hidden">
          <h1 className="py-1 text-2xl font-bold tracking-tight">
            {TABS.find((tab) => pathname.startsWith(tab.path))?.label}
          </h1>
          {!pathname.startsWith("/m/me") ? (
            <Link
              to="/m/me"
              aria-label={t("settings")}
              className="-mr-2 grid size-11 place-items-center rounded-full active:bg-[var(--track-accent-tint)]"
            >
              <SettingsIcon className="size-5" />
            </Link>
          ) : null}
        </header>
        <div
          key={pathname}
          className="mobile-route min-h-0 flex-1 overflow-y-auto overscroll-contain"
        >
          <Outlet />
        </div>
      </div>
      <MobileTimerComposer
        userId={session.user?.id ?? undefined}
        onDraftOpen={setDraftOpen}
        runningEntry={runningEntry}
        workspaceId={session.currentWorkspace.id}
      />

      {/* Bottom tab bar */}
      {/* Hidden while typing so the composer sits directly above the keyboard. */}
      <nav
        hidden={draftOpen}
        className="flex shrink-0 bg-[var(--track-panel)] pb-[env(safe-area-inset-bottom)] keyboard-open:hidden"
      >
        {TABS.map(({ path, label, Icon }) => {
          const active = pathname.startsWith(path);
          return (
            <Link
              key={path}
              aria-current={active ? "page" : undefined}
              className={`flex min-h-[48px] flex-1 flex-col items-center justify-center gap-0.5 py-1.5 text-[10px] [@media(max-height:480px)]:min-h-9 [@media(max-height:480px)]:flex-row [@media(max-height:480px)]:py-0 transition active:bg-white/5 ${
                active
                  ? "text-[var(--track-text-accent)] font-semibold"
                  : "font-medium text-[var(--track-text-muted)]"
              }`}
              to={path}
            >
              <span
                className={`grid h-7 w-12 place-items-center rounded-full ${active ? "bg-[var(--track-accent-tint)]" : ""}`}
              >
                <Icon className="size-5" />
              </span>
              <span>{label}</span>
            </Link>
          );
        })}
      </nav>
    </div>
  );
}
