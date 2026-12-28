/** Where the lists of notes are: each has an address by its chosen tags, and a page that is no list knows the one it was opened from. */

import { nameIn } from "./tags";

/** Stands among the chosen tags for "has no tags". No tag is empty. */
export const untagged = "";

/** The notes without tags have none to be narrowed by, so `untagged` is chosen alone. */
export const addressOf = (tags: string[]) =>
  tags.length === 0 ? "/" : tags.includes(untagged) ? "/?untagged" : `/?tags=${tags.map(encodeURIComponent).join(",")}`;

/** The tags in the address of a list, which a person may have typed. */
export function tagsIn(search: string): string[] {
  const asked = new URLSearchParams(search);

  return asked.has("untagged") ? [untagged] : [...new Set((asked.get("tags") ?? "").split(",").map((tag) => nameIn(`#${tag.trim()}`)).filter(Boolean))];
}

const storageKey = "lists";

/** The tags of the list that a page was opened from, by its entry in the history. They last as long as the tab, like that history. */
const openedFrom = readKept();

export const listBefore = (entry: string): string[] | undefined => openedFrom[entry];

export function keepList(entry: string, tags: string[]) {
  openedFrom[entry] = tags;
  try {
    sessionStorage.setItem(storageKey, JSON.stringify(openedFrom));
  } catch {
    // Blocked or full: after a reload of a note the way back is to all notes.
  }
}

function readKept(): Record<string, string[]> {
  try {
    return JSON.parse(sessionStorage.getItem(storageKey) ?? "{}");
  } catch {
    return {};
  }
}
