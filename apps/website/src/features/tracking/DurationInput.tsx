import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";

import { parseDurationInput } from "./duration-input.ts";

export type DurationCommitTrigger = "blur" | "enter";

interface DurationInputProps {
  /** Border colour classes used while the value is valid. */
  borderClassName: string;
  className: string;
  /** Current duration as formatted text, shown while the field is not being edited. */
  display: string;
  onCommit: (seconds: number, trigger: DurationCommitTrigger) => void;
  /** Current duration in seconds, committed again when Enter is pressed on unchanged text. */
  seconds: number;
  testId: string;
}

/**
 * Text field that shows the current duration and accepts a typed one such as
 * `25`, `10m`, `1h30` or `1:25` (see `parseDurationInput`).
 *
 * Enter or blur commits a valid value. Enter on an invalid value marks the
 * field and keeps the text so it can be fixed; blur or Escape on an invalid
 * value reverts to the current duration without committing anything.
 */
export function DurationInput({
  borderClassName,
  className,
  display,
  onCommit,
  seconds,
  testId,
}: DurationInputProps): ReactElement {
  const { t } = useTranslation("mobile");
  const [draft, setDraft] = useState<string | null>(null);
  const [invalid, setInvalid] = useState(false);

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
    if (parsed == null) {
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
      aria-label={t("duration")}
      className={`${className} ${invalid ? "border-rose-400" : borderClassName}`}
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
        } else if (event.key === "Escape") {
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
