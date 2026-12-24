// Whether the last click came from a mouse or a finger. One made with a key or a screen reader has no press before it.
let pressed = false;
let byPointer = false;
window.addEventListener("pointerdown", () => (pressed = true), true);
// A scroll with a finger is no click.
window.addEventListener("pointercancel", () => (pressed = false), true);
window.addEventListener("keydown", () => (pressed = byPointer = false), true);
window.addEventListener("click", () => ((byPointer = pressed), (pressed = false)), true);

/** Moves the focus, without a scroll unless told otherwise. After a press it shows no ring, which Safari would show whenever a script moves the focus. */
export function moveFocus(element: HTMLElement | null, preventScroll = true) {
  // A dialog that closes gives the focus back by itself, maybe with a ring, and a second focus could leave that as it is.
  if (byPointer) element?.blur();
  // A field shows its ring after a press too.
  element?.focus({ preventScroll, focusVisible: !byPointer || element.matches("input") });
}
