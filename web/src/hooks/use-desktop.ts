import { useSyncExternalStore } from "react";

/** A hook that tells whether the media query matches. */
function matching(media: string) {
  const query = window.matchMedia(media);
  const matches = () => query.matches;
  const subscribe = (notify: () => void) => {
    query.addEventListener("change", notify);
    return () => query.removeEventListener("change", notify);
  };

  return () => useSyncExternalStore(subscribe, matches, matches);
}

/** Tailwind's md breakpoint: room for the panel beside the text. */
export const useDesktop = matching("(min-width: 48rem)");

/** Tailwind's lg breakpoint: room for the history beside the text too. */
export const useWide = matching("(min-width: 64rem)");

/** Below md and without a mouse: the header has room for the arrow of the way back, and not for where it leads. */
export const usePhone = matching("(width < 48rem) and (pointer: coarse)");

/** From md up and with a mouse: room for many small buttons in a row. A phone on its side is as wide, but not for a finger. */
export const useWideTools = matching("(min-width: 48rem) and (pointer: fine)");

/** On touch the keyboard takes half of the screen, and comes and goes with the focus. */
export const isTouch = () => window.matchMedia("(pointer: coarse)").matches;
