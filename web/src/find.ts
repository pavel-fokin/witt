/** A search in the text on screen, for the places where the browser has no find of its own. */

/** A match never goes from one of these to another. */
const blocks = "address, article, aside, blockquote, dd, div, dl, dt, figure, h1, h2, h3, h4, h5, h6, li, ol, p, pre, section, table, tbody, td, th, thead, tr, ul, [data-change]";

/** Stands between blocks. No query has it, and `\s` does not match it. */
const wall = "\0";

/**
 * Where `query` is in the text of `root`, in any case of letters. A match may go through inline elements, as a word that
 * is bold in part, and a space in the query matches any run of spaces. Formulas are not searched, and neither is the old
 * text that a review puts into a note.
 */
export function findText(root: Element, query: string): Range[] {
  // Without the space that a phone adds after a suggested word.
  return query.trim() ? findPattern(root, new RegExp(literal(query), "giu")) : [];
}

/** The source of a pattern for a text, in which a space stands for any run of spaces. */
const literal = (text: string) => text.trim().split(/\s+/).map((word) => word.replace(/[\\^$.*+?()[\]{}|]/g, "\\$&")).join("\\s+");

function findPattern(root: Element, pattern: RegExp): Range[] {
  let text = "";
  const parts: { node: Text; start: number; end: number }[] = [];
  const walk = (element: Element) => {
    for (const node of element.childNodes) {
      if (node instanceof Text) {
        parts.push({ node, start: text.length, end: text.length + node.length });
        text += node.data;
      } else if (node instanceof Element) {
        if (node.matches("[data-old]")) continue;
        if (node.matches(".katex, .sr-only")) text += wall;
        else if (node.matches("br")) text += "\n";
        else if (node.matches(blocks)) {
          text += wall;
          walk(node);
          text += wall;
        } else walk(node);
      }
    }
  };
  walk(root);

  return Array.from(text.matchAll(pattern), ({ 0: match, index }) => {
    const end = index + match.length;
    // A line break is in no text node, so a match that starts or ends with one is cut to the text.
    const first = parts.find((part) => part.end > index)!;
    const last = parts.findLast((part) => part.start < end)!;
    const range = new Range();
    range.setStart(first.node, Math.max(0, index - first.start));
    range.setEnd(last.node, Math.min(last.node.length, end - last.start));
    return range;
  });
}

/** What stands at the ends of whole words, so not between two letters. Letters and numbers go on, as in `isLetter` on the server. */
const edge = String.raw`(?!(?<=[\p{L}\p{N}])[\p{L}\p{N}])`;

/** One edge for all the texts: with one for each, the browser takes long to make the pattern. */
const wholeWords = (sources: string[]) => new RegExp(`${edge}(?:${sources.join("|")})${edge}`, "gu");

/** What finds the words of a note that a search has matched. */
export const wordsPattern = (words: string[]) => wholeWords(words.toSorted((a, b) => b.length - a.length).map(literal));

/** What a search has shown of a note: a piece of its text, and the words in it that were found. */
export type Passage = { excerpt: string; matched: string[] };

/** Where the words of the passage are in the text of a note, `root`. If the passage is not there as it was, the first of the words. */
export function findPassage(root: Element, { excerpt, matched }: Passage): Range[] {
  // The first line, which can have others under it in its block.
  const title = new Range();
  const block = root.querySelector(".note-text")?.firstElementChild;
  if (block) title.selectNodeContents(block);
  const lineEnd = block?.querySelector("br");
  if (lineEnd) title.setEndBefore(lineEnd);
  // A passage is under the title, but one in it is better than none.
  const first = (ranges: Range[]) => ranges.find((range) => !title.isPointInRange(range.startContainer, range.startOffset)) ?? ranges[0];

  const words = findPattern(root, wordsPattern(matched));
  // By its words alone: the server adds dots at the ends and between the cells of a table.
  const parts = excerpt.match(/[\p{L}\p{N}]+/gu);
  const place = parts && first(findPattern(root, wholeWords([parts.join(String.raw`[^\p{L}\p{N}]+`)])));
  const inside = place ? words.filter((word) => place.isPointInRange(word.startContainer, word.startOffset)) : [];

  return inside.length > 0 || words.length === 0 ? inside : [first(words)];
}

/** The words found, as one text to find again if they stand side by side, or else the longest of them. */
export function textToFind(words: Range[]): string {
  if (words.length === 0) return "";

  const all = new Range();
  all.setStart(words[0].startContainer, words[0].startOffset);
  all.setEnd(words.at(-1)!.endContainer, words.at(-1)!.endOffset);
  const texts = words.map(String);
  const count = (text: string) => text.split(/\s+/).length;

  return count(String(all)) === count(texts.join(" ")) ? String(all) : texts.reduce((longest, text) => (text.length > longest.length ? text : longest));
}

/** All the matches, and the current one over them. Browsers without highlights only count and scroll. */
const marks = "highlights" in CSS ? { all: new Highlight(), current: new Highlight() } : undefined;
if (marks) {
  // Over the color of a tag.
  marks.all.priority = 1;
  marks.current.priority = 2;
  CSS.highlights.set("find", marks.all);
  CSS.highlights.set("find-current", marks.current);
}

/** Marks the matches on screen. With none, takes the marks away. */
export function markMatches(matches: Range[], current = 0) {
  if (!marks) return;

  marks.all.clear();
  marks.current.clear();
  for (const match of matches) marks.all.add(match);
  if (matches[current]) marks.current.add(matches[current]);
}

/** What is seen of the page: under the header, and over the keyboard of a phone and the panel of a review. */
function seen() {
  const { offsetTop, height } = window.visualViewport!;
  const panel = document.querySelector<HTMLElement>(".review-panel");
  return { top: Math.max(0, offsetTop) + 60, bottom: Math.min(offsetTop + height, panel?.offsetTop ?? Infinity) };
}

/** The first match at or below the top of what is seen, or else the first one. */
export function firstBelow(matches: Range[]) {
  const { top } = seen();
  return Math.max(0, matches.findIndex((match) => match.getBoundingClientRect().top >= top));
}

/** Scrolls, if it has to, so that the match is seen: first the wide tables and code around it, then the page. */
export function showMatch(match: Range) {
  for (let element = match.startContainer.parentElement; element && element !== document.body; element = element.parentElement) {
    if (element.scrollWidth <= element.clientWidth || !/auto|scroll/.test(getComputedStyle(element).overflowX)) continue;

    const box = element.getBoundingClientRect();
    const { left, right, width } = match.getBoundingClientRect();
    if (left < box.left || right > box.right) element.scrollLeft += left - box.left - (box.width - width) / 2;
  }

  const { top, bottom } = seen();
  const box = match.getBoundingClientRect();
  if (box.top < top || box.bottom > bottom) window.scrollBy(0, box.top - top - (bottom - top) / 3);
}
