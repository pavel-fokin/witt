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

/** Tailwind's md breakpoint: room for a column beside the text. */
export const useDesktop = atLeast("48rem");

/** Tailwind's lg breakpoint: room for a column on both sides of the text. */
export const useWide = atLeast("64rem");
