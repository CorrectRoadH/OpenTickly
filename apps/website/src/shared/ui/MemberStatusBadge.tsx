import { type ReactNode } from "react";

type MemberStatusBadgeProps = {
  children: ReactNode;
  tone: "success" | "danger" | "warning";
};

const toneClasses = {
  success: "bg-[var(--track-success-surface-strong)] text-[var(--track-success-text-strong)]",
  danger: "bg-[var(--track-danger-surface-muted)] text-[var(--track-danger-text-strong)]",
  warning: "bg-[var(--track-warning-surface-strong)] text-[var(--track-warning-text-strong)]",
};

export function MemberStatusBadge({ children, tone }: MemberStatusBadgeProps) {
  return (
    <span
      className={`inline-flex h-5 items-center rounded-[4px] px-1.5 text-[10px] font-medium uppercase tracking-[0.04em] ${toneClasses[tone]}`}
    >
      {children}
    </span>
  );
}
