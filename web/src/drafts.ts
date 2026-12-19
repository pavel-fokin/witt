import type { Note } from "./api";

/** What is in the editor. */
export type Text = { content: string };

/** The state of the note an edit started from or last saved. The server refuses a save if the note has moved on since. A draft from before the hash was kept has none. */
export type Base = Pick<Note, "id" | "revision" | "content"> & { hash?: string };

/** An edit that is not saved yet. A new note has no base. */
export type Draft = { text: Text; base?: Base };

// The server drops the blank lines around a note.
const trimBlankLines = (text: string) => text.replace(/^\s*$|^\s*\n|\n\s*$/g, "");

/** Whether saving would change the note. */
export function isChanged(text: Text, base?: Base): boolean {
  const content = trimBlankLines(text.content);
  return content !== trimBlankLines(base?.content ?? "");
}

const key = (base?: { id: string }) => `draft:${base?.id ?? "new"}`;

/** A draft from before tags were in the text: what was typed and the note it started from have them apart. */
type OldDraft = { text: { content: string; tags: string }; base?: Base & { tags: string[] } };

/** The tags go where the server moved those of the note: to the last line. A draft with no text stays empty, and is refused as before. */
function withTags(draft: Draft | OldDraft): Draft {
  if (!("tags" in draft.text)) return draft;

  const { text, base } = draft as OldDraft;
  const moved = (content: string, tags: string[]) => (content.trim() && tags.length > 0 ? `${trimBlankLines(content)}\n\n#${tags.join(" #")}` : content);
  const typed = text.tags.split(",").map((tag) => tag.trim().toLowerCase()).filter(Boolean);
  return { text: { content: moved(text.content, typed) }, base: base && { ...base, content: moved(base.content, base.tags) } };
}

/** The draft of a note, or of a new one. A page closed while it was saving leaves a draft that the note already has. */
export function readDraft(note?: Note): Draft | null {
  try {
    const kept: Draft | OldDraft | null = JSON.parse(localStorage.getItem(key(note)) ?? "null");
    const draft = kept && withTags(kept);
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
