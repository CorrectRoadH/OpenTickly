import { type ReactElement, useRef, useState } from "react";

import { parseDurationInput } from "./duration-input.ts";
import { type DurationFormat, formatClockDuration } from "./overview-data.ts";

type DurationInputProps = {
  ariaLabel: string;
  className: string;
  format: DurationFormat;
  onCommit: (seconds: number) => void;
  seconds: number;
  testId?: string;
};

/**
 * Editable duration field: shows the formatted duration and, on Enter or blur,
 * commits a typed duration such as `1.2`, `90`, `1:30` or `1h 30m`.
 * Escape cancels. Rejected input keeps the previous value and flags the field.
 */
export function DurationInput({
  ariaLabel,
  className,
  format,
  onCommit,
  seconds,
  testId,
}: DurationInputProps): ReactElement {
  const [draft, setDraft] = useState<string | null>(null);
  const [invalid, setInvalid] = useState(false);
  const cancelledRef = useRef(false);

  function commit(text: string) {
    setDraft(null);
    if (cancelledRef.current) {
      cancelledRef.current = false;
      return;
    }
    const parsed = parseDurationInput(text);
    setInvalid(parsed === null);
    if (parsed !== null) onCommit(parsed);
  }

  return (
    <input
      aria-invalid={invalid}
      aria-label={ariaLabel}
      className={`${className} ${invalid ? "border-rose-400" : ""}`}
      data-testid={testId}
      onBlur={(event) => {
        if (draft !== null) commit(event.currentTarget.value);
      }}
      onChange={(event) => {
        setDraft(event.target.value);
        setInvalid(false);
      }}
      onFocus={(event) => {
        setDraft(event.currentTarget.value);
        event.currentTarget.select();
      }}
      onKeyDown={(event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          event.currentTarget.blur();
        } else if (event.key === "Escape") {
          event.preventDefault();
          event.stopPropagation();
          cancelledRef.current = true;
          event.currentTarget.blur();
        }
      }}
      spellCheck={false}
      type="text"
      value={draft ?? formatClockDuration(seconds, format)}
    />
  );
}
