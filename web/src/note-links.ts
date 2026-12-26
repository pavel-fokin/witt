import type { NoteSummary } from "./api";
import { tag } from "./tags";

/** A note in the address of a link: `witt://notes/` and its id, the same in every witt. */
const address = /^witt:\/\/notes\/([0-9a-z]+)$/;

export const addressOf = (id: string) => `witt://notes/${id}`;

/** The id of the note that the address is for, or nothing for an address of something else. */
export const idIn = (href = "") => href.match(address)?.[1];

/** The page of that note. */
export function pageOf(href?: string): string | undefined {
  const id = idIn(href);
  return id && `/notes/${id}`;
}

/** The address that a text is, if it is nothing else. That of a page of a note here becomes the one that every witt knows. */
export function addressIn(text: string): string | undefined {
  const href = text.trim();
  if (idIn(href) || /^mailto:\S+$/i.test(href)) return href;
  if (!/^https?:\/\/\S+$/i.test(href) || !URL.canParse(href)) return;

  const { origin, pathname } = new URL(href);
  const id = origin === location.origin && pathname.match(/^\/notes\/([0-9a-z]+)$/)?.[1];
  return id ? addressOf(id) : href;
}

/** The address in a text that is only a link in markdown. */
export function addressInLink(text: string): string | undefined {
  const href = text.trim().match(/^\[(?:(?!\]\().)*\]\(([^()\s]+)\)$/)?.[1];
  return href && addressIn(href);
}

const scheme = /^(https?:\/\/|mailto:)/i;

/** Whether the address is for the browser or the mail app. */
export const leadsOut = (href: string) => scheme.test(href);

/** An address as people write it. */
export const shortAddress = (href: string) => href.replace(scheme, "");

/** The whole address of what is written so, such as example.com/page or a@example.com. */
export function fullAddress(text: string): string | undefined {
  if (/^[^\s/@]+\.\p{L}{2,}(:\d+)?([/?#]\S*)?$/u.test(text)) return `https://${text}`;
  if (/^[^\s/@]+@[^\s/@]+\.\p{L}{2,}$/u.test(text)) return `mailto:${text}`;
}

/** Whether the words of a link only say its address. */
export const saysAddress = (words: string, href: string) => words === href || words === shortAddress(href);

/** Whether such words are a link also without markdown. example.com is not. */
export const linksItself = (words: string, href: string) => saysAddress(words, href) && /^(https?:\/\/|www\.|\S+@)/i.test(words);

/**
 * The notes that a text asks for: the one with that id, then those with all its words in the title. Titles that start
 * with the text come first, a whole title before them, and otherwise the notes keep their order.
 */
export function findNotes(text: string, notes: NoteSummary[]): NoteSummary[] {
  const asked = text.trim().toLowerCase();
  const words = asked.split(/\s+/);
  const rank = ({ id, title }: NoteSummary) => {
    const lower = title.toLowerCase();
    if (id === asked) return 0;
    if (lower === asked) return 1;
    if (!words.every((word) => lower.includes(word))) return 4;
    // A title can start with a mark, as a quote does.
    return lower.replace(/^[^\p{L}\p{N}]+/u, "").startsWith(asked) ? 2 : 3;
  };
  const ranks = new Map(notes.map((note) => [note, rank(note)]));
  return notes.filter((note) => ranks.get(note)! < 4).sort((a, b) => ranks.get(a)! - ranks.get(b)!);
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

/** The words of a link to the note, when the person gives none. */
export const nameOf = ({ id, title }: Pick<NoteSummary, "id" | "title">) => linkText(title) || id;

/** A link to the note, in markdown. */
export const linkTo = (note: Pick<NoteSummary, "id" | "title">) => `[${nameOf(note).replace(/[\\[\]]/g, "\\$&")}](${addressOf(note.id)})`;
