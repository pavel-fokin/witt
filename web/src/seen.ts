import { useSyncExternalStore } from "react";
import type { NoteSummary } from "./api";

/** The revision of each note that the person read last in this browser. */
type Seen = Record<string, number>;

const key = "seen";
const changed = new EventTarget();

let raw: string | null = null;
let seen: Seen = {};

/** The same object until the storage changes, as `useSyncExternalStore` needs. */
function read(): Seen {
  try {
    const stored = localStorage.getItem(key);
    if (stored !== raw) {
      raw = stored;
      seen = JSON.parse(stored ?? "{}");
    }
  } catch {
    // Blocked or broken: no note counts as read, so none is marked as changed.
  }

  return seen;
}

export function markSeen({ id, revision }: Pick<NoteSummary, "id" | "revision">) {
  if ((read()[id] ?? 0) >= revision) return;

  try {
    localStorage.setItem(key, JSON.stringify({ ...read(), [id]: revision }));
  } catch {
    // Blocked or full: the mark stays until the next time.
  }

  changed.dispatchEvent(new Event("change"));
}

function subscribe(update: () => void) {
  changed.addEventListener("change", update);
  // From another tab.
  window.addEventListener("storage", update);

  return () => {
    changed.removeEventListener("change", update);
    window.removeEventListener("storage", update);
  };
}

/** Tells whether a note has changed since the person read it. A note never opened here is not marked: a new browser would mark them all. */
export function useChangedSinceRead() {
  const last = useSyncExternalStore(subscribe, read);

  return ({ id, revision }: NoteSummary) => id in last && last[id] < revision;
}
