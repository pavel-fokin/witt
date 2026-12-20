import { useSyncExternalStore } from "react";
import type { NoteSummary, RevisionSummary } from "./api";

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

const readingsKey = "readings";

/**
 * What the last readings of a note say about its changes: those of agents after the revision `after` are new. `from` is
 * the revision read before a reading that does not know yet whose changes it found.
 */
type Reading = { after?: number; from?: number };

function readings(): Record<string, Reading> {
  try {
    return JSON.parse(localStorage.getItem(readingsKey) ?? "{}");
  } catch {
    // Blocked or broken: only the latest change counts as new.
    return {};
  }
}

function keepReading(id: string, reading: Reading) {
  try {
    localStorage.setItem(readingsKey, JSON.stringify({ ...readings(), [id]: reading }));
  } catch {
    // Blocked or full.
  }
}

/** The person reads the note, so it is seen at once. With `same`, they go on reading, and what was new for them stays so. */
export function startReading({ id, revision }: Pick<NoteSummary, "id" | "revision">, same: boolean) {
  const before = read()[id];
  // An earlier reading that was cut short started lower. A note never opened here has nothing to start from.
  if (!same && before < revision) keepReading(id, { from: before, ...readings()[id] });

  markSeen({ id, revision });
}

/**
 * With the agents' revisions known, what they changed since the last reading becomes new, and what was new until now is
 * older. The person's own saves change neither. Tells after which revision the changes are new, and if that has moved.
 */
export function whatIsNew(id: string, agents: RevisionSummary[]): { after?: number; moved: boolean } {
  const { after, from } = readings()[id] ?? {};
  const moved = from !== undefined && agents.some(({ number }) => number > from);

  return { after: moved ? from : after, moved };
}

/** The changes are on screen. Until then the next reading has to find them too. */
export const finishReading = (id: string, after?: number) => keepReading(id, { after });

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
