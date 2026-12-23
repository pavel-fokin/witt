import { useEffect, useEffectEvent, useRef } from "react";
import { recordRead } from "../api";

/** How long a note is on the screen before it counts as read. */
const readAfter = 5000;

/**
 * Tells the server that the person has read a note, once for each time it is opened, when it has been on the screen for
 * 5 seconds in all: time in a hidden tab does not count. `opening` tells one opening from the next: the note and the
 * revision in the address. `revision` is that of the text on the screen, which can change while it is open.
 */
export function useReadMark(id: string, revision: number, opening = id) {
  // Kept from one run of the effect to the next: StrictMode makes two of them.
  const last = useRef({ opening, seen: 0, told: false });
  // A read that is lost is no harm, so nothing is said and there is no second try.
  const tell = useEffectEvent(() => void recordRead(id, revision).catch(() => {}));

  useEffect(() => {
    if (last.current.opening !== opening) last.current = { opening, seen: 0, told: false };
    const mark = last.current;
    let since: number | undefined; // when it came on the screen, while it is there
    let timer: number | undefined;

    const stop = () => {
      if (since === undefined) return;
      clearTimeout(timer);
      mark.seen += performance.now() - since;
      since = undefined;
    };
    const follow = () => {
      stop();
      if (mark.told || document.visibilityState !== "visible") return;
      since = performance.now();
      timer = window.setTimeout(() => {
        mark.told = true;
        tell();
      }, readAfter - mark.seen);
    };

    follow();
    document.addEventListener("visibilitychange", follow);
    return () => {
      stop();
      document.removeEventListener("visibilitychange", follow);
    };
  }, [opening]);
}
