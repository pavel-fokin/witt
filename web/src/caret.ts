/** Old text that a review puts into a note is not the note's, so no place is in it. */
const old = "[data-old]";

/**
 * A place in a text: before or after one of its characters, and how far from the top of the window the person sees it.
 * The note has the same text when it is read and when it is edited. Only the spaces differ, so they are not counted.
 */
export type Caret = {
  char: number;
  after: boolean;
  top?: number;
  /** Where the selection that ends here starts, if there is one. */
  anchor?: Caret;
};

type Point = { node: Node; offset: number };

/** The place at a point of the window. */
export function caretAt(root: HTMLElement, x: number, y: number): Caret | undefined {
  const point = textAt(x, y);
  if (point && root.contains(point.node)) return caretOf(root, point.node, point.offset);
}

/** The place of the first line on screen, under the page header. */
export function firstSeen(root: HTMLElement | null): Caret | undefined {
  if (!root) return;

  const { left, top } = root.getBoundingClientRect();
  const place = caretAt(root, left + 1, Math.max(top + 14, 80));
  if (!place) return;

  // What a version shows as removed is not in its text.
  let { char } = place;
  for (const removed of root.querySelectorAll("[data-change=removed]")) {
    const over = place.char - charsBefore(root, removed, 0);
    if (over > 0) char -= Math.min(over, countChars(removed.textContent));
  }

  return { ...place, char };
}

/** Without the spaces. */
const countChars = (text: string) => text.replace(/\s/g, "").length;

/** How many characters `root` has before a point. */
function charsBefore(root: Node, node: Node, offset: number): number {
  const range = document.createRange();
  range.setStart(root, 0);
  range.setEnd(node, offset);
  const part = range.cloneContents();
  part.querySelectorAll(old).forEach((element) => element.remove());
  return countChars(part.textContent);
}

/** The place at a point of the document. */
export function caretOf(root: HTMLElement, node: Node, offset: number): Caret {
  const chars = charsBefore(root, node, offset);

  // A place between two blocks is at both of them. The character it touches tells which one.
  const before = chars === 0 || (node instanceof Text && /\S/.test(node.data.charAt(offset)));
  const caret = { char: before ? chars : chars - 1, after: !before };
  return { ...caret, top: topOf(root, caret) };
}

/** The text selected in `root`, up to the place where the selection ends. */
export function selectedIn(root: HTMLElement): Caret | undefined {
  const { anchorNode, anchorOffset, focusNode, focusOffset, isCollapsed } = getSelection()!;
  if (isCollapsed || !root.contains(anchorNode) || !root.contains(focusNode)) return;

  return { ...caretOf(root, focusNode!, focusOffset), anchor: caretOf(root, anchorNode!, anchorOffset) };
}

/** The point of the document at a place. Past the end of the text it is the end; an empty text has none. */
export function pointOf(root: HTMLElement, caret: Caret): Point | undefined {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let left = caret.char;
  let end: Point | undefined;

  while (walker.nextNode()) {
    const node = walker.currentNode as Text;
    if (node.parentElement!.closest(old)) continue;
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

const topOf = (root: HTMLElement, caret: Caret) => boxOf(root, caret)?.top;

/** The box of the character at a place. An empty text has none. */
function boxOf(root: HTMLElement, caret: Pick<Caret, "char">): DOMRect | undefined {
  const point = pointOf(root, { char: caret.char, after: false });
  if (!point) return;

  const range = document.createRange();
  range.setStart(point.node, point.offset);
  range.setEnd(point.node, Math.min(point.offset + 1, (point.node as Text).length));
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
