import { useSyncExternalStore } from "react";
import type { NoteSummary } from "./api";

/** The revision of each note that the person read last in this browser, or of one not opened yet, that it had when it was first in the list. */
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
      const value: unknown = JSON.parse(stored ?? "{}");
      seen = value && typeof value === "object" ? (value as Seen) : {};
    }
  } catch {
    // Blocked or broken: no note counts as seen, so none is marked as changed.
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

/** A note new to this browser counts as seen as it is now. So a new browser marks none, and what changes later is marked also in a note never opened. */
export function startSeeing(notes: NoteSummary[]) {
  const known = read();
  const added = notes.filter(({ id }) => !(id in known));
  if (!added.length) return;

  try {
    localStorage.setItem(key, JSON.stringify({ ...Object.fromEntries(added.map(({ id, revision }) => [id, revision])), ...known }));
  } catch {
    // Blocked or full: they are not marked when they change.
  }
}

const reviewKey = "reviewed";

/**
 * Where the count of a note's changes starts: what agents did after the revision `base` is shown. `viewed` is the
 * revision whose changes the person has looked at: once an agent goes past it, the count starts there anew.
 */
export type Reading = { base: number; viewed?: number };

/** Those that could not be stored, because the storage is blocked or full: they are kept as long as the page is. */
const unstored: Record<string, Reading> = {};

function readings(): Record<string, Reading> {
  try {
    return JSON.parse(localStorage.getItem(reviewKey) ?? "{}") ?? {};
  } catch {
    // Blocked or broken.
    return {};
  }
}

export function reading(id: string): Reading | undefined {
  const found = unstored[id] ?? readings()[id];
  return typeof found?.base === "number" ? found : undefined;
}

export function keepReading(id: string, next: Reading) {
  try {
    localStorage.setItem(reviewKey, JSON.stringify({ ...readings(), [id]: next }));
    delete unstored[id];
  } catch {
    unstored[id] = next;
  }
}

/**
 * The person opens the note, so it is seen. The first time, the count of changes starts at what they saw last, or at
 * what is there. A sync conflict can make the revision lower, and then the count starts no later than it.
 */
export function startReading({ id, revision }: Pick<NoteSummary, "id" | "revision">) {
  const last = reading(id);
  const { base, viewed } = last ?? { base: read()[id] ?? revision };
  if (!last || base > revision || (viewed ?? 0) > revision) {
    keepReading(id, { base: Math.min(base, revision), viewed: viewed === undefined ? undefined : Math.min(viewed, revision) });
  }
  markSeen({ id, revision });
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

/** Tells whether a note has changed since the person read it, or since it was first in the list. */
export function useChangedSinceRead() {
  const last = useSyncExternalStore(subscribe, read);

  return ({ id, revision }: NoteSummary) => id in last && last[id] < revision;
}
