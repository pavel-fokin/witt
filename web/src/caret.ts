import type { Node as Block } from "./agent-changes";
import { writtenFormula } from "./formulas";

/** Old text that a review puts into a note is not the note's, so no place is in it. */
const old = "[data-old]";

/** A drawn formula. The attribute has how it is written, which is what counts. */
const formula = "[data-written]";

/**
 * A place in a text: before or after one of its characters, and how far from the top of the window the person sees it.
 * The note has the same text when it is read and when it is edited. Only the spaces differ, so they are not counted, and
 * the formulas, which count as they are written. A place in a formula is the one before it.
 */
export type Caret = {
  char: number;
  after: boolean;
  top?: number;
};

type Point = { node: Node; offset: number };

/** The place at a point of the window. */
export function caretAt(root: HTMLElement, x: number, y: number): Caret | undefined {
  const point = textAt(x, y);
  if (!point || !root.contains(point.node)) return;

  // Beside or under a formula, as in the room after the text, it is the place after it.
  const drawn = formulaAt(point.node);
  if (drawn) {
    // Its own box can be as wide as the text, and lower than its signs.
    const signs = document.createRange();
    signs.selectNodeContents(drawn.querySelector(".katex-html") ?? drawn);
    const { right, bottom } = signs.getBoundingClientRect();
    if (x > right || y > bottom) return caretOf(root, drawn.parentNode!, indexOf(drawn) + 1);
  }

  return caretOf(root, point.node, point.offset);
}

/** The place of the first line on screen, under the page header, in the text as the page shows it. */
export function firstShown(root: HTMLElement): Caret | undefined {
  const { left, top } = root.getBoundingClientRect();
  return caretAt(root, left + 1, Math.max(top + 12, 80));
}

/** The same place in the text of the note, to go to on another page. */
export function firstSeen(root: HTMLElement | null): Caret | undefined {
  const place = root && firstShown(root);
  if (!place) return;

  // What a version shows as removed is not in its text.
  let { char } = place;
  for (const removed of root.querySelectorAll("[data-change=removed]")) {
    const over = place.char - charsBefore(root, removed, 0);
    if (over > 0) char -= Math.min(over, charsIn(removed.cloneNode(true) as Element));
  }

  return { ...place, char };
}

const formulaAt = (node: Node) => (node instanceof Element ? node : node.parentElement!).closest(formula);

const indexOf = (node: Node) => [...node.parentNode!.childNodes].indexOf(node as ChildNode);

const writtenIn = (drawn: Element) => drawn.getAttribute("data-written")!;

/** Without the spaces. */
const countChars = (text: string) => text.replace(/\s/g, "").length;

/** How many characters a copy of a part of the text has. */
function charsIn(part: Element | DocumentFragment): number {
  part.querySelectorAll(old).forEach((element) => element.remove());
  part.querySelectorAll(formula).forEach((drawn) => drawn.replaceWith(writtenIn(drawn)));
  return countChars(part.textContent);
}

/** How many characters `root` has before a point. */
function charsBefore(root: Node, node: Node, offset: number): number {
  const range = document.createRange();
  range.setStart(root, 0);
  range.setEnd(node, offset);
  return charsIn(range.cloneContents());
}

/** The place at a point of the document. */
export function caretOf(root: HTMLElement, node: Node, offset: number): Caret {
  const drawn = formulaAt(node);
  if (drawn) {
    node = drawn.parentNode!;
    offset = indexOf(drawn);
  }

  // The start of a paragraph is that of its text, not the end of what is above.
  const next = node.childNodes[offset];
  if (next instanceof Text) {
    node = next;
    offset = 0;
  }

  const chars = charsBefore(root, node, offset);

  // A place between two blocks is at both of them. The character it touches tells which one.
  const before = drawn !== null || chars === 0 || (node instanceof Text && /\S/.test(node.data.charAt(offset)));
  const caret = { char: before ? chars : chars - 1, after: !before };
  return { ...caret, top: topOf(root, caret) };
}

/** The point of the document at a place. Past the end of the text it is the end; an empty text has none. */
export function pointOf(root: HTMLElement, caret: Caret): Point | undefined {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT, (node) => {
    if (node instanceof Text) return node.parentElement!.closest(formula) ? NodeFilter.FILTER_SKIP : NodeFilter.FILTER_ACCEPT;
    if ((node as Element).matches(old)) return NodeFilter.FILTER_REJECT;
    return (node as Element).matches(formula) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_SKIP;
  });
  let left = caret.char;
  let end: Point | undefined;

  while (walker.nextNode()) {
    const node = walker.currentNode as Text | Element;
    if (node instanceof Element) {
      const length = countChars(writtenIn(node));
      if (left < length) return { node, offset: 0 };
      left -= length;
      continue;
    }
    for (const { index } of node.data.matchAll(/\S/g)) {
      if (left-- === 0) return { node, offset: caret.after ? index + 1 : index };
      end = { node, offset: index + 1 };
    }
  }

  return end;
}

/** Scrolls the page so that the place is where the person saw it. */
export function scrollToPlace(root: HTMLElement, caret: Caret) {
  const top = topOf(root, caret);
  if (top !== undefined && caret.top !== undefined) window.scrollBy(0, top - caret.top);
}

/** The top of the character at a place, or of the formula. An empty text has none. */
function topOf(root: HTMLElement, caret: Caret): number | undefined {
  const point = pointOf(root, { char: caret.char, after: false });
  if (!point) return;
  if (!(point.node instanceof Element)) return boxOfChar(point.node as Text, point.offset).top;

  // After a formula it is that of its last line, as where it is written.
  const { top, bottom } = point.node.getBoundingClientRect();
  return caret.after ? Math.max(top, bottom - 20) : top;
}

function boxOfChar(text: Text, offset: number): DOMRect {
  const range = document.createRange();
  range.setStart(text, offset);
  range.setEnd(text, Math.min(offset + 1, text.length));
  return range.getBoundingClientRect();
}

function textAt(x: number, y: number): Point | null {
  if ("caretPositionFromPoint" in document) {
    const position = document.caretPositionFromPoint(x, y);
    return position && { node: position.offsetNode, offset: position.offset };
  }

  // Older Safari has only this one.
  const range = (document as Document).caretRangeFromPoint(x, y);
  return range && { node: range.startContainer, offset: range.startOffset };
}

/** Where in the source a character of the read text is. `tree` is the source parsed, and `char` is as in a `Caret`. */
export function placeInSource(source: string, tree: Block, char: number): number {
  let left = char;
  let at = 0;
  /** How many times each is referred to, in the order of their numbers. */
  const footnotes = new Map<string, number>();

  /** What is read of a node with no others in it. */
  const textOf = ({ type, value = "", identifier = "", position }: Block) => {
    if (type === "footnoteReference") {
      footnotes.set(identifier, (footnotes.get(identifier) ?? 0) + 1);
      return `${[...footnotes.keys()].indexOf(identifier) + 1}`;
    }
    return type === "math" || type === "inlineMath" ? writtenFormula(source.slice(at, position?.end.offset), value, type === "math") : value;
  };

  /** Looks for the letters of the node in the source, one after the other. Returns whether it came to the place. */
  const visit = (node: Block, last: number): boolean => {
    at = node.position?.start.offset ?? at;
    const end = node.position?.end.offset ?? last;
    if (node.children?.some((child) => visit(child, end))) return true;

    const letters = node.children ? [] : (textOf(node).match(/\S/g) ?? []);
    // The language of code is not read.
    if (node.type === "code" && /^(```|~~~)/.test(source.slice(at, at + 3))) at = source.indexOf("\n", at) + 1;
    for (const letter of letters) {
      const found = source.indexOf(letter, at);
      // One written by its name, as &mdash;, is not there.
      const isThere = found !== -1 && found < end;
      if (isThere) at = found;
      if (left-- <= 0) return true;
      if (isThere) at++;
    }

    // An address after the words of a link is not read either.
    if (node.position) at = end;
    return false;
  };

  const isFootnote = ({ type }: Block) => type === "footnoteDefinition";
  if (tree.children!.some((block) => !isFootnote(block) && visit(block, source.length))) return at;

  // The footnotes are read under the text and a heading. Each ends with the arrows back, ↩ and then ↩2.
  left -= "Footnotes".length;
  for (const [id, count] of footnotes) {
    const footnote = tree.children!.find((block) => isFootnote(block) && block.identifier === id);
    if (footnote && visit(footnote, source.length)) return at;
    for (let i = 1; i <= count; i++) left -= i === 1 ? 1 : `↩${i}`.length;
    if (left < 0) return at;
  }
  return source.length;
}

/** How far from the top of the window a place in the source is. A field does not say it, so a copy of its text does. */
export function topInBox(box: HTMLTextAreaElement, at: number): number {
  const copy = document.createElement("div");
  copy.className = "invisible min-w-0 [grid-area:1/1]";
  copy.textContent = box.value;
  box.after(copy);
  const { top } = boxOfChar(copy.firstChild as Text, at);
  copy.remove();

  return top;
}
