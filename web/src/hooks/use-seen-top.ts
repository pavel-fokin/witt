import { useEffect, useEffectEvent } from "react";

/** While `active`, keeps a length in the style of the page, as the keyboard and the scroll change what is seen of it. */
function useSeen(property: string, measure: (seen: VisualViewport) => number, active: boolean) {
  const set = useEffectEvent(() => document.documentElement.style.setProperty(property, `${Math.max(0, measure(window.visualViewport!))}px`));

  useEffect(() => {
    if (!active) return;

    const seen = window.visualViewport!;
    const follow = () => set();
    follow();
    seen.addEventListener("resize", follow);
    seen.addEventListener("scroll", follow);

    return () => {
      document.documentElement.style.removeProperty(property);
      seen.removeEventListener("resize", follow);
      seen.removeEventListener("scroll", follow);
    };
  }, [property, active]);
}

/**
 * With the keyboard open, iOS moves the page up under the edge of the screen, and the header with it. While `active`,
 * --seen-top says how far. One caller at a time may be active.
 */
export const useSeenTop = (active = true) => useSeen("--seen-top", (seen) => seen.offsetTop, active);

/** The keyboard of iOS also lies over the bottom of the page, which keeps its height. While `active`, --covered says how much of it is under the keyboard. */
export const useCovered = (active: boolean) =>
  useSeen("--covered", (seen) => document.documentElement.clientHeight - seen.offsetTop - seen.height, active);
