import { type ReactElement, useState } from "react";

import { parseDurationInput } from "./duration-input.ts";
import { type DurationFormat, formatClockDuration } from "./overview-data.ts";

export type DurationCommitTrigger = "blur" | "enter";

type DurationInputProps = {
  ariaLabel: string;
  borderClassName?: string;
  className: string;
  format: DurationFormat;
  onCommit: (seconds: number, trigger: DurationCommitTrigger) => void;
  seconds: number;
  testId?: string;
};

/**
 * Editable duration field: shows the formatted duration and, on Enter or blur,
 * commits a typed duration such as `1.2`, `25`, `1:30`, `1h30` or `1h 30m`.
 * On Enter, invalid input stays in place with `aria-invalid="true"` so the user
 * can fix a typo. On blur or Escape, invalid input reverts and clears the error.
 */
export function DurationInput({
  ariaLabel,
  borderClassName = "",
  className,
  format,
  onCommit,
  seconds,
  testId,
}: DurationInputProps): ReactElement {
  const [draft, setDraft] = useState<string | null>(null);
  const [invalid, setInvalid] = useState(false);
  const display = formatClockDuration(seconds, format);

  function reset() {
    setDraft(null);
    setInvalid(false);
  }

  function commit(trigger: DurationCommitTrigger) {
    if (draft === null) return;

    if (draft.trim() === display) {
      reset();
      if (trigger === "enter" && seconds > 0) onCommit(seconds, trigger);
      return;
    }

    const parsed = parseDurationInput(draft);
    if (parsed === null) {
      if (trigger === "enter") {
        setInvalid(true);
      } else {
        reset();
      }
      return;
    }

    reset();
    onCommit(parsed, trigger);
  }

  return (
    <input
      aria-invalid={invalid}
      aria-label={ariaLabel}
      className={`${className} ${invalid ? "border-rose-400 focus:border-rose-400" : borderClassName}`}
      data-testid={testId}
      onBlur={() => commit("blur")}
      onChange={(event) => {
        setDraft(event.target.value);
        setInvalid(false);
      }}
      onFocus={(event) => {
        setDraft(display);
        event.currentTarget.select();
      }}
      onKeyDown={(event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          event.stopPropagation();
          commit("enter");
        } else if (event.key === "Escape" && (draft !== null || invalid)) {
          event.preventDefault();
          event.stopPropagation();
          reset();
        }
      }}
      spellCheck={false}
      type="text"
      value={draft ?? display}
    />
  );
}
