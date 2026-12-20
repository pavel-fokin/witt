const start = String.raw`(?<![^\s([])#`;
const word = String.raw`[\p{L}\p{N}][\p{L}\p{M}\p{N}-]*`;

/** A tag, by the rules of `FindTags` on the server: it has a letter, and comes after a space, a bracket or nothing. */
export const tag = new RegExp(String.raw`${start}(?=[\p{N}-]*\p{L})${word}(?!_*[\p{L}\p{M}\p{N}-])`, "gu");

/** A tag that is not finished, at the end of the text before the caret. Its group is the tag without the #. */
export const unfinishedTag = new RegExp(`${start}(${word})$`, "u");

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
