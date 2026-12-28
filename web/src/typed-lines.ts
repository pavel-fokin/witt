/**
 * The lines of a text in the editor. In a paragraph of the text itself, Enter makes a line break, so two of them leave a
 * blank line. When the text is saved that is where one paragraph ends and the next starts. A paragraph that was opened
 * from markdown has a blank line under it, as a margin, and a paragraph without text is one more blank line.
 */
import { Fragment, Slice, type Mark, type Node, type ResolvedPos, type Schema } from "@milkdown/kit/prose/model";
import { AllSelection, EditorState, Selection, TextSelection, type Command, type Transaction } from "@milkdown/kit/prose/state";
import { joinForward, joinTextblockBackward } from "@milkdown/kit/prose/commands";
import { ReplaceStep } from "@milkdown/kit/prose/transform";

export const isBreak = (node?: Node | null) => node?.type.name === "hardbreak";
const isParagraph = (node?: Node | null) => node?.type.name === "paragraph";

/** Whether the paragraph shows something other than blank lines. */
export const hasText = (paragraph: Node) => paragraph.children.some((node) => !isBreak(node) && (!node.isText || !!node.text!.trim()));

/** Whether the place is in a paragraph of the text itself, and not of a list, a quote or a table. */
export const inLines = ($place: ResolvedPos) => $place.depth === 1 && isParagraph($place.parent);

/** A line break that is saved as only a new line. */
const softBreak = (schema: Schema) => schema.nodes.hardbreak.create({ isInline: true });

/** The lines of a plain text, for a paragraph. */
export const linesFrom = (schema: Schema, text: string) =>
  Fragment.fromArray(text.split("\n").flatMap((line, index) => [...(index ? [softBreak(schema)] : []), ...(line ? [schema.text(line)] : [])]));

/** Where a line, or some that follow each other, starts and ends in its paragraph. */
type Line = { start: number; end: number };

const isBlank = (line?: Line) => !!line && line.start === line.end;

/** The lines as one piece, if there are any. */
const together = (lines: Line[]): Line[] => (lines.length ? [{ start: lines[0].start, end: lines.at(-1)!.end }] : []);

function linesOf(paragraph: Node): Line[] {
  const lines = [{ start: 0, end: paragraph.content.size }];
  paragraph.forEach((node, offset) => {
    if (!isBreak(node)) return;
    lines.at(-1)!.end = offset;
    lines.push({ start: offset + 1, end: paragraph.content.size });
  });
  return lines;
}

/** The line that the place is in, as places in the document. */
export function lineAt($place: ResolvedPos): { from: number; to: number } {
  const { start, end } = linesOf($place.parent).find((line) => $place.parentOffset <= line.end)!;
  return { from: $place.start() + start, to: $place.start() + end };
}

/** The spaces at the end of a line mean nothing, and two before a line break would mean something else. */
function trimmed(line: Node[]): Node[] {
  const nodes = [...line];
  while (nodes.at(-1)?.isText && !nodes.at(-1)!.text!.trim()) nodes.pop();
  const last = nodes.at(-1);
  if (last?.isText) nodes[nodes.length - 1] = last.cut(0, last.text!.trimEnd().length);
  return nodes;
}

/** A break keeps only the marks that go on after it: ** next to it would mark nothing. Code would take it away. */
const markBreaks = (nodes: Node[]) =>
  nodes.map((node, index) => {
    if (!isBreak(node)) return node;
    const goesOn = (mark: Mark) => !mark.type.spec.code && [index - 1, index + 1].every((beside) => nodes[beside] && mark.isInSet(nodes[beside].marks));
    return node.mark(node.marks.filter(goesOn));
  });

/** The paragraphs that markdown has for one of the editor: those between its blank lines, and an empty one for each blank line more. `blocksIn` finds the blocks of the text that have blank lines of their own. */
export function paragraphsOf(paragraph: Node, blocksIn: (text: string) => { from: number; to: number }[]): Fragment[] {
  const lines: { before?: Node; nodes: Node[] }[] = [{ nodes: [] }];
  for (const node of paragraph.children) {
    if (isBreak(node)) lines.push({ before: node, nodes: [] });
    else lines.at(-1)!.nodes.push(node);
  }
  if (lines.length === 1) return [paragraph.content];

  // Dollars in code or in bold do not start one.
  const blocks = blocksIn(paragraph.children.map((node) => (isBreak(node) ? "\n" : node.marks.length === 0 && node.text ? node.text : "\ufffc".repeat(node.nodeSize))).join(""));
  const result: Node[][] = [];
  let afterText = false;
  let start = 0;
  for (const { before, nodes } of lines) {
    const line = trimmed(nodes);
    const inBlock = blocks.some(({ from, to }) => from < start && start <= to);
    start += nodes.reduce((size, node) => size + node.nodeSize, 1);
        if (inBlock || (line.length && afterText)) result.at(-1)!.push(before!, ...line);
    // The first blank line after a text only ends it.
    else if (line.length || !afterText) result.push(line);
    afterText = inBlock || line.length > 0;
  }
  // At the end every blank line counts, as the text ends anyway.
  if (!afterText && result.some((line) => line.length)) result.push([]);
  return result.map((nodes) => Fragment.fromArray(markBreaks(nodes)));
}

/** The slice with the breaks of its paragraphs of another kind. Those in lists and the like stay. */
function withBreaks(slice: Slice, isInline: boolean): Slice {
  const change = (nodes: readonly Node[]): Node[] =>
    nodes.map((node) => {
      if (isBreak(node)) return node.type.create({ isInline }, null, node.marks);
      return isParagraph(node) ? node.copy(Fragment.fromArray(change(node.children))) : node;
    });
  return new Slice(Fragment.fromArray(change(slice.content.content)), slice.openStart, slice.openEnd);
}

/** Other programs show only a hard break as a new line. */
export const copied = (slice: Slice) => withBreaks(slice, false);

/** What is pasted among the lines of a text gets breaks as the others have. */
export const pasted = (slice: Slice, { selection }: EditorState) => (selection.$from.depth === 1 ? withBreaks(slice, true) : slice);

/** Enter among the lines of a text. What is typed on the new line is plain. */
export const breakLine: Command = (state, dispatch) => {
  const { $from, $to } = state.selection;
  if (!(state.selection instanceof TextSelection) || !inLines($from) || !inLines($to)) return false;

  dispatch?.(state.tr.replaceSelectionWith(softBreak(state.schema), false).setStoredMarks([]).scrollIntoView());
  return true;
};

/** Joins only the line at `place` with the block before or after it that is no paragraph, as a heading. The other lines stay. */
function joinOneLine(state: EditorState, place: number, join: Command, dispatch?: (tr: Transaction) => void): boolean {
  const { doc, selection } = state;
  const taken = takeLines(EditorState.create({ doc, selection: TextSelection.create(doc, place) }), true);
  if (!taken.docChanged) return false;

  taken.setSelection(TextSelection.create(taken.doc, taken.mapping.map(selection.head)));
  return join(stateOf(taken), dispatch && ((tr) => dispatch(follow(taken, tr).scrollIntoView())));
}

/** Backspace at the start of a line: takes away the blank line above, or joins the text with the line above. */
export const joinLineBefore: Command = (state, dispatch) => {
  const { $from, empty } = state.selection;
  if (!empty || !inLines($from)) return false;
  if (isBreak($from.nodeBefore)) {
    dispatch?.(state.tr.delete($from.pos - 1, $from.pos).scrollIntoView());
    return true;
  }

  const index = $from.index(0);
  const before = index > 0 ? state.doc.child(index - 1) : undefined;
  if ($from.parentOffset > 0) return false;
  if (before?.isTextblock && !before.type.spec.code && !before.content.size && !isParagraph(before)) {
    dispatch?.(state.tr.delete($from.before() - before.nodeSize, $from.before()).scrollIntoView());
    return true;
  }
  if (!isParagraph(before)) return !!before?.content.size && joinOneLine(state, $from.pos, joinTextblockBackward, dispatch);

  const tr = state.tr;
  const seam = $from.before() - 1;
  const asLines = hasText(before!);
  if (asLines) {
    joinAsLines(tr, $from.start());
    // The line that the caret goes to is over the text that follows, so it is in one paragraph with that.
    for (let last = $from.parent, next = index + 1; !hasText(last) && isParagraph(state.doc.maybeChild(next)); next++) {
      last = state.doc.child(next);
      joinAsLines(tr, tr.doc.resolve(seam).end() + 2);
    }
  } else tr.join($from.before());
  dispatch?.(tr.setSelection(TextSelection.create(tr.doc, seam + (asLines ? 1 : 0))).scrollIntoView());
  return true;
};

/** Delete at the end of a line, the same the other way. */
export const joinLineAfter: Command = (state, dispatch) => {
  const { $from, empty } = state.selection;
  if (!empty || !$from.depth) return false;
  if (!inLines($from)) {
    // At the very end of a heading, a list or the like.
    const isEnd = $from.pos + $from.depth === $from.after(1) && ($from.depth > 1 || $from.parent.content.size > 0);
    const next = isEnd ? state.doc.nodeAt($from.after(1)) : null;
    if (!isParagraph(next)) return false;

    const place = $from.after(1) + 1;
    if (!isBreak(next!.firstChild)) return joinOneLine(state, place, joinForward, dispatch);
    dispatch?.(state.tr.delete(place, place + 1).scrollIntoView());
    return true;
  }
  if (isBreak($from.nodeAfter)) {
    dispatch?.(state.tr.delete($from.pos, $from.pos + 1).scrollIntoView());
    return true;
  }

  const next = state.doc.maybeChild($from.index(0) + 1);
  if ($from.parentOffset < $from.parent.content.size || !isParagraph(next)) return false;

  const tr = state.tr;
  if (next!.content.size === 0) tr.delete($from.after(), $from.after() + next!.nodeSize);
  else {
    if (hasText($from.parent) && hasText(next!)) joinAsLines(tr, $from.after() + 1);
    else tr.join($from.after());
    tr.setSelection(TextSelection.create(tr.doc, $from.pos));
  }
  dispatch?.(tr.scrollIntoView());
  return true;
};

/**
 * Takes the lines at the caret or in the selection out of their paragraphs, as a format is for a whole paragraph. They
 * become one paragraph, or with `each` one for every line that is not blank.
 */
export function takeLines(state: EditorState, each: boolean): Transaction {
  const { tr, doc, selection } = state;
  const isAll = selection instanceof AllSelection;
  if (!isAll && !(selection instanceof TextSelection)) return tr;

  const { from, to, empty } = selection;
  let { anchor, head } = selection;
  const paragraphs: { node: Node; start: number }[] = [];
  doc.forEach((node, at) => {
    if (isParagraph(node) && from <= at + node.nodeSize - 1 && to >= at + 1) paragraphs.push({ node, start: at + 1 });
  });

  // From the end, so that the paragraphs before stay at their places.
  for (const { node, start } of paragraphs.reverse()) {
    const lines = linesOf(node);
    // A selection that starts at the very end of a line, or ends at its very start, has nothing of it.
    const taken = lines.filter((line) => (empty ? from >= start + line.start && from <= start + line.end : from < start + line.end && to > start + line.start));
    if (taken.length === 0) continue;

    const written = taken.filter((line) => !isBlank(line));
    const own = !each ? together(taken) : written.length ? written : [taken[0]];
    // The blank line next to what is taken is now the space between two paragraphs.
    const first = lines.indexOf(taken[0]);
    const next = first + taken.length;
    const above = together(lines.slice(0, isBlank(lines[first - 1]) ? first - 1 : first));
    const below = together(lines.slice(isBlank(lines[next]) ? next + 1 : next));

    // What is between two pieces becomes the seam of two paragraphs. From the end, so that the pieces before stay.
    const pieces = [...above, ...own, ...below];
    const seam = new Slice(Fragment.from([node.copy(), node.copy()]), 1, 1);
    tr.delete(start + pieces.at(-1)!.end, start + node.content.size);
    for (let i = pieces.length - 1; i > 0; i--) tr.step(new ReplaceStep(start + pieces[i - 1].end, start + pieces[i].start, seam));
    tr.delete(start, start + pieces[0].start);

    // The selection stays in what is taken.
    const [least, most] = [start + own[0].start, start + own.at(-1)!.end];
    [anchor, head] = [anchor, head].map((place) => (place < start || place > start + node.content.size ? place : Math.max(least, Math.min(place, most))));
  }
  return tr.docChanged && !isAll ? tr.setSelection(TextSelection.create(tr.doc, tr.mapping.map(anchor), tr.mapping.map(head))) : tr;
}

/** The same text without the plugins, which could change it in between. */
export const stateOf = ({ doc, selection }: Transaction) => EditorState.create({ doc, selection });

/** Does in `tr` what was done in another one, which started from its text. */
export function follow(tr: Transaction, next: Transaction): Transaction {
  next.steps.forEach((step) => tr.step(step));
  return tr.setSelection(Selection.fromJSON(tr.doc, next.selection.toJSON()));
}

/** Makes lines of one paragraph of two paragraphs that follow each other. `start` is where the text of the second one starts. */
export function joinAsLines(tr: Transaction, start: number) {
  const $start = tr.doc.resolve(start);
  if (!inLines($start) || !isParagraph(tr.doc.maybeChild($start.index(0) - 1))) return;

  tr.join(start - 1).insert(start - 2, softBreak(tr.doc.type.schema));
}
