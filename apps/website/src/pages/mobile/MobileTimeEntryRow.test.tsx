/* @vitest-environment jsdom */
import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vite-plus/test";
import { MobileTimeEntryRow } from "./MobileTimeEntryRow.tsx";

vi.mock("../../app/i18n.ts", () => ({ default: { language: "en" } }));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("../../shared/query/useUserPreferences.ts", () => ({
  useUserPreferences: () => ({ durationFormat: "improved" }),
}));
function setup() {
  vi.useFakeTimers();
  const edit = vi.fn(),
    actions = vi.fn(),
    resume = vi.fn();
  render(
    <MobileTimeEntryRow
      entry={{ id: 42, description: "Design", duration: 100 }}
      onEdit={edit}
      onContinue={resume}
      onActions={actions}
    />,
  );
  const target = screen.getByLabelText("editTimeEntry");
  fireEvent.pointerDown(target, {
    pointerId: 1,
    isPrimary: true,
    clientX: 120,
    clientY: 50,
    button: 0,
  });
  return { target, edit, actions, resume };
}
afterEach(() => {
  vi.useRealTimers();
});
it("opens actions on hold without a trailing edit", () => {
  const { target, actions, edit } = setup();
  void act(() => vi.advanceTimersByTime(600));
  fireEvent.pointerUp(target, { pointerId: 1 });
  fireEvent.click(target, { detail: 1 });
  expect(actions).toHaveBeenCalledTimes(1);
  expect(edit).not.toHaveBeenCalled();
});
it("leaves vertical scrolling alone", () => {
  const { target, actions } = setup();
  fireEvent.pointerMove(target, { pointerId: 1, clientX: 125, clientY: 120 });
  void act(() => vi.advanceTimersByTime(600));
  expect(actions).not.toHaveBeenCalled();
  expect(screen.queryByTestId("mobile-entry-reveal")).toBeNull();
});
it.each([60, 180])("reveals a button on a swipe to %i without executing it", (clientX) => {
  const { target, actions, resume, edit } = setup();
  fireEvent.pointerMove(target, { pointerId: 1, clientX, clientY: 52 });
  fireEvent.pointerUp(target, { pointerId: 1, clientX, clientY: 52 });
  fireEvent.click(target, { detail: 1 });
  expect(edit).not.toHaveBeenCalled();
  expect(actions).not.toHaveBeenCalled();
  expect(resume).not.toHaveBeenCalled();
  fireEvent.click(screen.getByTestId("mobile-entry-reveal"));
  expect(clientX < 120 ? actions : resume).toHaveBeenCalledTimes(1);
});
