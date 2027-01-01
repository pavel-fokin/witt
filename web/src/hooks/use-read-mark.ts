import { useEffect, useEffectEvent, useRef, useState } from "react";
import { isUnavailable, recordRead } from "../api";

/** How long a note is on the screen before it counts as read. */
const readAfter = 5000;

/**
 * Tells the server that the person has read a note, once for each time it is opened, when it has been on the screen for
 * 5 seconds in all: time in a hidden tab does not count. `opening` tells one opening from the next: the note and the
 * revision in the address. `revision` and `hash` are those of the text on the screen, which can change while it is open.
 * With `unread` it is by somebody else and new to the person, and has 5 seconds of its own. The hash tells it from another
 * text that a sync puts under the same number.
 */
export function useReadMark(id: string, { revision, hash }: { revision: number; hash?: string }, opening = id, unread = false) {
  // Kept from one run of the effect to the next: StrictMode makes two of them.
  const last = useRef({ opening, hash, seen: 0, told: false });
  const [attempt, setAttempt] = useState(0);

  // Without the read the note would stay unread on other devices, so what the server could not take is told again after 5 more seconds.
  const tell = useEffectEvent((mark: typeof last.current) => {
    mark.told = true;
    recordRead(id, revision).catch((error) => {
      if (!isUnavailable(error)) return;
      mark.seen = 0;
      mark.told = false;
      setAttempt((last) => last + 1);
    });
  });

  useEffect(() => {
    if (last.current.opening !== opening || (unread && last.current.hash !== hash)) last.current = { opening, hash, seen: 0, told: false };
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
        stop();
        tell(mark);
      }, readAfter - mark.seen);
    };

    follow();
    document.addEventListener("visibilitychange", follow);
    return () => {
      stop();
      document.removeEventListener("visibilitychange", follow);
    };
  }, [opening, unread && hash, attempt]);
}
