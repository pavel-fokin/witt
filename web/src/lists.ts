/** Where the lists of notes are: each has an address by its chosen tags, and a page that is no list knows the one it was opened from. */

import { nameIn } from "./tags";

/** Stands among the chosen tags for "has no tags". No tag is empty. */
export const untagged = "";

/** Stands there for "other people have it too". No tag has a space. */
export const shared = " ";

/** Whether the list is that of all shared notes. */
export const isSharedList = (chosen: string[]) => chosen.length === 1 && chosen[0] === shared;

/** Not one of these two. */
export const isTag = (tag: string) => tag !== untagged && tag !== shared;

/** The notes without tags have none to be narrowed by, so `untagged` is chosen alone. */
export function addressOf(chosen: string[]) {
  if (chosen.includes(untagged)) return "/?untagged";

  const tags = chosen.filter(isTag).map(encodeURIComponent).join(",");
  const asked = [chosen.includes(shared) && "shared", tags && `tags=${tags}`].filter(Boolean).join("&");
  return asked ? `/?${asked}` : "/";
}

/** The tags in the address of a list, which a person may have typed. */
export function tagsIn(search: string): string[] {
  const asked = new URLSearchParams(search);

  if (asked.has("untagged")) return [untagged];

  const tags = (asked.get("tags") ?? "").split(",").map((tag) => nameIn(`#${tag.trim()}`)).filter(Boolean);
  return [...new Set([...(asked.has("shared") ? [shared] : []), ...tags])];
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
