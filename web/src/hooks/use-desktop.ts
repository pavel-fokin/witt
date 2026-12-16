import { useSyncExternalStore } from "react";

// Tailwind's md breakpoint.
const query = window.matchMedia("(min-width: 48rem)");

const isDesktop = () => query.matches;

export const useDesktop = () =>
  useSyncExternalStore(
    (notify) => {
      query.addEventListener("change", notify);
      return () => query.removeEventListener("change", notify);
    },
    isDesktop,
    isDesktop,
  );
