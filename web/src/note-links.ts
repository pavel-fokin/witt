import { tag } from "./tags";

/** A note in the address of a link: `witt://notes/` and its id, the same in every witt. */
const address = /^witt:\/\/notes\/([0-9a-z]+)$/;

export const addressOf = (id: string) => `witt://notes/${id}`;

/** The page of the note that the address is for, or nothing for an address of something else. */
export function pageOf(href = ""): string | undefined {
  const id = href.match(address)?.[1];
  return id && `/notes/${id}`;
}

/**
 * The end of a text where a link to a note is being typed, on one line. Its group is what was typed of the title. A space
 * right after the brackets says that they are only brackets.
 */
export const unfinishedLink = /\[\[(?!\s)([^[\]\n]*)$/;

const longest = 60;

/** The title as the text of a link: without the marks that would show, or make a tag of the note it stands in, and cut if long. */
export function linkText(title: string): string {
  const clean = title
    .replace(/\[([^[\]]*)\]\([^()\s]*\)/g, "$1")
    .replace(/\*\*|`/g, "")
    .replace(tag, (found) => found.slice(1))
    .trim();
  const letters = [...clean];
  if (letters.length <= longest) return clean;

  const cut = letters.slice(0, longest).join("");
  return `${cut.replace(/\s+\S*$/, "").replace(/[\s,.:;–—-]+$/, "")}…`;
}
