import { useEffect } from "react";

/**
 * With the keyboard open, iOS moves the page up under the edge of the screen, and the header with it. While `active`,
 * --seen-top says how far. One caller at a time may be active.
 */
export function useSeenTop(active = true) {
  useEffect(() => {
    if (!active) return;

    const seen = window.visualViewport!;
    const { style } = document.documentElement;
    const follow = () => style.setProperty("--seen-top", `${Math.max(0, seen.offsetTop)}px`);
    follow();
    seen.addEventListener("resize", follow);
    seen.addEventListener("scroll", follow);

    return () => {
      style.removeProperty("--seen-top");
      seen.removeEventListener("resize", follow);
      seen.removeEventListener("scroll", follow);
    };
  }, [active]);
}
