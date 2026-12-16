import { useRef } from "react";
import { useTranslation } from "react-i18next";
export function MobileDraftGrip({ close, disabled }: { close: () => void; disabled: boolean }) {
  const { t } = useTranslation("mobile");
  const y = useRef(0);
  return (
    <button
      type="button"
      aria-label={t("minimizeDraft")}
      disabled={disabled}
      className="grid h-6 w-full shrink-0 touch-none place-items-center keyboard-open:h-6"
      onPointerDown={(e) => {
        if (!e.isPrimary || e.button !== 0) return;
        y.current = e.clientY;
        e.currentTarget.setPointerCapture(e.pointerId);
      }}
      onPointerMove={(e) => {
        if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
        e.currentTarget.parentElement?.style.setProperty(
          "--pull",
          Math.max(0, e.clientY - y.current) + "px",
        );
      }}
      onLostPointerCapture={(e) => e.currentTarget.parentElement?.style.removeProperty("--pull")}
      onPointerUp={(e) => {
        e.currentTarget.parentElement?.style.removeProperty("--pull");
        if (e.currentTarget.hasPointerCapture(e.pointerId) && e.clientY - y.current > 64) close();
      }}
      onClick={(e) => {
        if (e.detail === 0 || Math.abs(e.clientY - y.current) < 6) close();
      }}
    >
      <span className="h-1 w-10 rounded-full bg-[var(--track-text-muted)] opacity-50" />
    </button>
  );
}
