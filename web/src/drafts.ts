import type { Note } from "./api";

/** What is in the editor's fields. */
export type Text = { content: string; tags: string; reason: string };

/** The state of the note an edit started from or last saved. The server refuses a save if the note has moved on since. */
export type Base = Pick<Note, "id" | "revision" | "content" | "tags">;

/** An edit that is not saved yet. A new note has no base. */
export type Draft = { text: Text; base?: Base };

export const parseTags = (text: string) =>
  text
    .split(",")
    .map((tag) => tag.trim())
    .filter(Boolean);

// The server drops the blank lines around a note.
const trimBlankLines = (text: string) => text.replace(/^\s*$|^\s*\n|\n\s*$/g, "");

/** Whether saving would change the note. A reason alone changes nothing. */
export function isChanged(text: Text, base?: Base): boolean {
  const content = trimBlankLines(text.content);
  if (!base) return content !== "";

  return content !== trimBlankLines(base.content) || parseTags(text.tags).join() !== base.tags.join();
}

const key = (base?: { id: string }) => `draft:${base?.id ?? "new"}`;

/** The draft of a note, or of a new one. A page closed while it was saving leaves a draft that the note already has. */
export function readDraft(note?: Note): Draft | null {
  try {
    const draft: Draft | null = JSON.parse(localStorage.getItem(key(note)) ?? "null");
    if (draft && isChanged(draft.text, note)) return draft;

    removeDraft(note);
  } catch {
    // Site storage is blocked: there are no drafts.
  }

  return null;
}

export function writeDraft(draft: Draft) {
  try {
    localStorage.setItem(key(draft.base), JSON.stringify(draft));
  } catch {
    // Blocked or full: the text is still in the editor and is saved when the person finishes.
  }
}

export function removeDraft(base?: { id: string }) {
  try {
    localStorage.removeItem(key(base));
  } catch {
    // Blocked: there is none.
  }
}
