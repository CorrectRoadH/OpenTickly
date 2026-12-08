/*
 * Answers "would reloading this page now lose something?" for the update
 * policy. The DOM check covers in-progress typing and open editors without
 * every feature having to register; the running-timer probe adds app state
 * the DOM cannot show.
 */

type Probe = () => boolean;

let runningTimerProbe: Probe = () => false;

export function setRunningTimerProbe(probe: Probe): void {
  runningTimerProbe = probe;
}

function isEditableElement(element: Element | null): boolean {
  if (!element) return false;
  if (element instanceof HTMLTextAreaElement || element instanceof HTMLSelectElement) return true;
  if (element instanceof HTMLInputElement) {
    return !["button", "checkbox", "radio", "reset", "submit", "range", "color"].includes(
      element.type,
    );
  }
  return element instanceof HTMLElement && element.isContentEditable;
}

export function hasUnsavedWork(doc: Document = document): boolean {
  if (isEditableElement(doc.activeElement)) return true;
  return doc.querySelector('[role="dialog"], [role="alertdialog"], dialog[open]') !== null;
}

export function hasRunningTimer(): boolean {
  return runningTimerProbe();
}
