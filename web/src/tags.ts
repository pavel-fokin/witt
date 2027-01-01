import type { Element } from "./tasks";

const start = String.raw`(?<![^\s([])#`;
const word = String.raw`[\p{L}\p{N}][\p{L}\p{M}\p{N}-]*`;

/** A tag, by the rules of `FindTags` on the server: it has a letter, and comes after a space, a bracket or nothing. */
export const tag = new RegExp(String.raw`${start}(?=[\p{N}-]*\p{L})${word}(?!_*[\p{L}\p{M}\p{N}-])`, "gu");

/** A tag that is not finished, at the end of the text before the caret. Its group is empty just after #, then the letters typed. */
export const unfinishedTag = new RegExp(`${start}(${word}|)$`, "u");

/** The tag that the text is, in small letters as the server makes them: one for each, so a Σ at the end of a word is a σ too. */
export const nameIn = (text: string) => Array.from(text.slice(1), (letter) => [...letter.toLowerCase()][0]).join("");

/** The name, or a part of it, that the person has typed for a tag, with the # or without. */
export const nameTyped = (text: string) => nameIn(`#${text.trim().replace(/^#/, "")}`);

/** What the page's tree calls a tag where a press on it leads to its notes. */
export const tagElement = "note-tag";

/** A rehype plugin that puts each tag into a `tagElement`, but not in a link, which leads elsewhere, in code, or in the old text of a review. */
export function rehypeTags() {
  const visit = (node: Element) => {
    if (["a", "code", "pre", tagElement].includes(node.tagName!) || node.properties?.dataOld !== undefined) return;

    node.children = node.children?.flatMap((child) => (child.type === "text" ? split(child.value!) : child));
    node.children?.forEach(visit);
  };

  return visit;
}

/** The text in pieces, with the tags in their elements. */
function split(text: string): Element[] {
  const nodes: Element[] = [];
  let end = 0;
  for (const { 0: found, index } of text.matchAll(tag)) {
    if (index > end) nodes.push({ type: "text", value: text.slice(end, index) });
    nodes.push({ type: "element", tagName: tagElement, properties: {}, children: [{ type: "text", value: found }] });
    end = index + found.length;
  }
  if (end < text.length) nodes.push({ type: "text", value: text.slice(end) });

  return nodes;
}

/** The tags on screen. Browsers from before 2026 may not have highlights: there a tag looks like the text around it. */
const shown = "highlights" in CSS ? new Highlight() : undefined;
if (shown) CSS.highlights.set("tag", shown);

/** Those of each text: a card can show another one over the note. */
const colored = new WeakMap<HTMLElement, Range[]>();

function dropColor(root: HTMLElement) {
  colored.get(root)?.forEach((range) => shown?.delete(range));
  colored.delete(root);
}

/**
 * Colors the tags of a text on screen, as `::highlight(tag)` says. The elements stay as they are, so the caret keeps its
 * place, and the text looks the same when it is read and when it is edited. Returns what takes the color away.
 */
export function colorTags(root: HTMLElement) {
  dropColor(root);

  const ranges: Range[] = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (shown && walker.nextNode()) {
    const node = walker.currentNode as Text;
    for (const { 0: text, index } of node.data.matchAll(tag)) {
      // In #a#b only the first is a tag, also when it is an element of its own.
      if (index === 0 && node.previousElementSibling?.matches(".tag-link")) continue;
      if (node.parentElement!.closest("code, pre")) break;

      const range = new Range();
      range.setStart(node, index);
      range.setEnd(node, index + text.length);
      shown.add(range);
      ranges.push(range);
    }
  }

  colored.set(root, ranges);
  return () => dropColor(root);
}
