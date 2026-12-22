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
  if (!query.trim()) return [];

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

  // Without the space that a phone adds after a suggested word.
  const pattern = query.trim().split(/\s+/).map((word) => word.replace(/[\\^$.*+?()[\]{}|]/g, "\\$&")).join("\\s+");

  return Array.from(text.matchAll(new RegExp(pattern, "giu")), ({ 0: match, index }) => {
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
