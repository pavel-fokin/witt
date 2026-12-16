/** A place in a text to edit, and how far from the top of the window the person sees it. */
export type Caret = { offset: number; top?: number };

/**
 * The place in the markdown of what is rendered at a point. Markdown puts `data-start` and `data-end` on its blocks.
 * From the start of the block, every rendered character is looked up in the source, which steps over the marks between.
 */
export function caretAt(content: string, x: number, y: number): Caret {
  const point = textAt(x, y);
  const element = point?.node instanceof Element ? point.node : point?.node.parentElement;
  const block = element?.closest<HTMLElement>("[data-start]");
  if (!point || !block) return { offset: content.length };

  const range = document.createRange();
  range.setStart(block, 0);
  range.setEnd(point.node, point.offset);
  const before = range.toString();
  const [next] = block.textContent.slice(before.length);

  const end = Number(block.dataset.end);
  let offset = Number(block.dataset.start);
  // The language of a code block is not rendered.
  if (block.closest("pre") && /^(```|~~~)/.test(content.slice(offset))) offset = content.indexOf("\n", offset) + 1;

  const find = (char: string) => {
    const found = content.indexOf(char, offset);
    return found < end ? found : -1;
  };

  for (const char of before) {
    const found = find(char);
    if (found !== -1) offset = found + char.length;
  }

  // Past the marks before the character pressed, such as the # of a heading.
  return { offset: next ? Math.max(offset, find(next)) : offset, top: y };
}

function textAt(x: number, y: number): { node: Node; offset: number } | null {
  if ("caretPositionFromPoint" in document) {
    const position = document.caretPositionFromPoint(x, y);
    return position && { node: position.offsetNode, offset: position.offset };
  }

  // Older Safari has only this one.
  const range = (document as Document).caretRangeFromPoint(x, y);
  return range && { node: range.startContainer, offset: range.startOffset };
}

/** Puts the caret into the textarea and scrolls the page so that its line is where the person pressed. */
export function placeCaret(area: HTMLTextAreaElement, { offset, top }: Caret) {
  area.focus({ preventScroll: true });
  area.setSelectionRange(offset, offset);
  if (top !== undefined) window.scrollBy(0, caretTop(area) - top);
}

/** Where the caret is in the textarea, to show the same place when the note is read again. */
export const caretIn = (area: HTMLTextAreaElement): Caret => ({ offset: area.selectionStart, top: caretTop(area) });

/** Scrolls the page so that the block edited last is where its source was on screen. */
export function showPlace(article: HTMLElement, { offset, top }: Caret) {
  const block = [...article.querySelectorAll<HTMLElement>("[data-start]")].findLast((element) => Number(element.dataset.start) <= offset);
  if (block && top !== undefined) window.scrollBy(0, block.getBoundingClientRect().top - top);
}

/** The middle of the caret's line. A textarea does not tell where it is, so the text before it is laid out in a copy. */
function caretTop(area: HTMLTextAreaElement): number {
  const copy = document.createElement("div");
  copy.className = area.className;
  copy.style.cssText = `position: absolute; visibility: hidden; flex: none; min-height: 0; white-space: pre-wrap; overflow-wrap: break-word; width: ${area.clientWidth}px`;
  copy.textContent = area.value.slice(0, area.selectionStart);
  const mark = document.createElement("span");
  mark.textContent = "\u200b";
  copy.append(mark);
  area.after(copy);
  const line = mark.offsetTop + mark.offsetHeight / 2;
  copy.remove();

  return area.getBoundingClientRect().top + line;
}
