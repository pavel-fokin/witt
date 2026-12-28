import { useEffect, useRef } from "react";
import { useNavigation } from "react-router";
import { isTouch } from "../hooks/use-desktop";

const fieldId = "keyboard-field";

/**
 * For a press on a link to a new note. iOS shows the keyboard only for a focus given while the press is handled, and the
 * editor opens after the page has loaded. So an unseen field gets the focus at once, and the editor takes it from there.
 */
export function openKeyboard(event: React.MouseEvent) {
  // With a key held, the link is for the browser.
  if (isTouch() && !event.metaKey && !event.altKey && !event.ctrlKey && !event.shiftKey) document.getElementById(fieldId)!.focus({ preventScroll: true });
}

/** The unseen field. It stays when the page changes, or the keyboard would close. What is typed in it is lost. */
export function KeyboardField() {
  const field = useRef<HTMLInputElement>(null);
  const loading = useNavigation().state === "loading";

  // The page that has opened may be another one, with nothing to type in. An editor has the focus by now.
  useEffect(() => {
    if (!loading) field.current!.blur();
  }, [loading]);

  // iOS zooms in on a field with a text smaller than 16px.
  return (
    <input ref={field} id={fieldId} aria-hidden tabIndex={-1} autoComplete="off" className="pointer-events-none fixed top-0 left-0 size-px text-base opacity-0" />
  );
}
