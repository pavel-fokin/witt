import { useSyncExternalStore } from "react";
import { ownKey } from "./account";
import type { NoteSummary } from "./api";

/** The revision of each note that the person opened last in this browser. */
type Seen = Record<string, number>;

const seenKey = () => ownKey("seen");
const reviewedKey = () => ownKey("reviewed");

const changed = new EventTarget();

let raw: string | null = null;
let seen: Seen = {};

/** The same object until the storage changes, as `useSyncExternalStore` needs. */
function read(): Seen {
  try {
    const stored = localStorage.getItem(seenKey());
    if (stored !== raw) {
      raw = stored;
      const value: unknown = JSON.parse(stored ?? "{}");
      seen = value && typeof value === "object" ? (value as Seen) : {};
    }
  } catch {
    // Blocked or broken: only the server tells what was read.
  }

  return seen;
}

export function markSeen({ id, revision }: Pick<NoteSummary, "id" | "revision">) {
  if ((read()[id] ?? 0) >= revision) return;

  try {
    localStorage.setItem(seenKey(), JSON.stringify({ ...read(), [id]: revision }));
  } catch {
    // Blocked or full: the mark stays until the next time.
  }

  changed.dispatchEvent(new Event("change"));
}

/**
 * Where the count of a note's changes starts: what others did after the revision `base` is shown. `viewed` is the
 * revision whose changes the person has looked at: once somebody goes past it, the count starts there anew.
 */
export type Reading = { base: number; viewed?: number };

/** Those that could not be stored, because the storage is blocked or full: they are kept as long as the page is. */
const unstored: Record<string, Reading> = {};

function readings(): Record<string, Reading> {
  try {
    return JSON.parse(localStorage.getItem(reviewedKey()) ?? "{}") ?? {};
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
    localStorage.setItem(reviewedKey(), JSON.stringify({ ...readings(), [id]: next }));
    delete unstored[id];
  } catch {
    unstored[id] = next;
  }
}

/** The count of a note new to this browser starts at what it is now, so that what changes before it is first opened is counted. */
export function startCounting(notes: NoteSummary[]) {
  const known = readings();
  const added = notes.filter(({ id }) => !(id in known));
  if (!added.length) return;

  const last = read();
  try {
    localStorage.setItem(reviewedKey(), JSON.stringify({ ...Object.fromEntries(added.map(({ id, revision }) => [id, { base: last[id] ?? revision }])), ...known }));
  } catch {
    // Blocked or full: the count starts when the note is opened.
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

/** Tells whether somebody else has made or changed a note since the person read it. The server learns of a read some seconds after the note is opened, and this browser at once. */
export function useChangedSinceRead() {
  const last = useSyncExternalStore(subscribe, read);

  return ({ id, revision, unread }: NoteSummary) => !!unread && (last[id] ?? 0) < revision;
}
