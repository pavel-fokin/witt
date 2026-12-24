import { useSyncExternalStore } from "react";

/** A hook that tells whether the window is at least this wide. */
function atLeast(width: string) {
  const query = window.matchMedia(`(min-width: ${width})`);
  const matches = () => query.matches;
  const subscribe = (notify: () => void) => {
    query.addEventListener("change", notify);
    return () => query.removeEventListener("change", notify);
  };

  return () => useSyncExternalStore(subscribe, matches, matches);
}

/** Tailwind's md breakpoint: room for the panel beside the text. */
export const useDesktop = atLeast("48rem");

/** Tailwind's lg breakpoint: room for the history beside the text too. */
export const useWide = atLeast("64rem");
