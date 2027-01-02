import { ownKey } from "./account";
import type { Note } from "./api";

/** What is in the editor. */
export type Text = { content: string };

/** The state of the note an edit started from or last saved. If the note has moved on since, a save is merged into it. A draft from before the hash was kept has none. */
export type Base = Pick<Note, "id" | "revision" | "content"> & { hash?: string };

/** An edit that is not saved yet. A new note has no base, and may have the tags that it was opened with. `sent` is a save that had no answer. */
export type Draft = { text: Text; base?: Base; tags?: string[]; sent?: { id: string; content: string } };

// The server drops the blank lines around a note.
const trimBlankLines = (text: string) => text.replace(/^\s*$|^\s*\n|\n\s*$/g, "");

/** The last line of a note with these tags. */
export const tagLine = (tags: string[] = []) => tags.map((tag) => `#${tag}`).join(" ");

/** Whether saving would change the note. A new one with nothing but the tags it was opened with is not written yet. */
export function isChanged({ text: { content }, base, tags }: Draft): boolean {
  if (base) return trimBlankLines(content) !== trimBlankLines(base.content);

  const given = tagLine(tags).split(" ");
  return content.split(/\s+/).some((word) => word && !given.includes(word));
}

const key = (base?: { id: string }) => ownKey(`draft:${base?.id ?? "new"}`);

/** A draft from before tags were in the text: what was typed and the note it started from have them apart. */
type OldDraft = { text: { content: string; tags: string }; base?: Base & { tags: string[] } };

/** The tags go where the server moved those of the note: to the last line. A draft with no text stays empty, and is refused as before. */
function withTags(draft: Draft | OldDraft): Draft {
  if (!("tags" in draft.text)) return draft;

  const { text, base } = draft as OldDraft;
  const moved = (content: string, tags: string[]) => (content.trim() && tags.length > 0 ? `${trimBlankLines(content)}\n\n${tagLine(tags)}` : content);
  const typed = text.tags.split(",").map((tag) => tag.trim().toLowerCase()).filter(Boolean);
  return { text: { content: moved(text.content, typed) }, base: base && { ...base, content: moved(base.content, base.tags) } };
}

/** As it is kept, or null. It fails if site storage is blocked. */
function keptDraft(base?: { id: string }): Draft | null {
  const kept: Draft | OldDraft | null = JSON.parse(localStorage.getItem(key(base)) ?? "null");
  return kept && withTags(kept);
}

/** The draft of a note, or of a new one. A page closed while it was saving leaves a draft that the note already has. */
export function readDraft(note?: Note): Draft | null {
  try {
    const draft = keptDraft(note);
    if (draft && isChanged({ ...draft, base: note })) return draft;

    removeDraft(note);
  } catch {
    // Site storage is blocked: there are no drafts.
  }

  return null;
}

/** What was written in a note that the person no longer has, and is not saved. */
export function unsavedText(id: string): string | undefined {
  try {
    const draft = keptDraft({ id });
    if (draft && isChanged(draft) && draft.text.content.trim()) return draft.text.content;
  } catch {
    // As above.
  }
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
