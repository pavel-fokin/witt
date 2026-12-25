import {
  commandsCtx,
  documentSerializerCtx,
  Editor,
  editorViewCtx,
  editorViewOptionsCtx,
  keymapCtx,
  markdownSourceKey,
  preserveSourceCtx,
  remarkCtx,
  remarkStringifyOptionsCtx,
  rootCtx,
} from "@milkdown/kit/core";
import { clipboard } from "@milkdown/kit/plugin/clipboard";
import { history } from "@milkdown/kit/plugin/history";
import { trailing } from "@milkdown/kit/plugin/trailing";
import {
  commonmark,
  emphasisStarInputRule,
  emphasisUnderscoreInputRule,
  linkSchema,
  paragraphSchema,
  remarkPreserveEmptyLinePlugin,
  splitListItemCommand,
  strongInputRule,
  syncHeadingIdPlugin,
} from "@milkdown/kit/preset/commonmark";
import { gfm, remarkGFMPlugin, strikethroughInputRule, taskCheckboxPlugin } from "@milkdown/kit/preset/gfm";
import { getMarkRange } from "@milkdown/kit/prose";
import { setBlockType, toggleMark } from "@milkdown/kit/prose/commands";
import { closeHistory, undo, undoDepth } from "@milkdown/kit/prose/history";
import type { MarkType, Node } from "@milkdown/kit/prose/model";
import { liftListItem, wrapInList } from "@milkdown/kit/prose/schema-list";
import { EditorState, Selection, TextSelection, type Command, type Transaction } from "@milkdown/kit/prose/state";
import { canJoin } from "@milkdown/kit/prose/transform";
import { Decoration, DecorationSet, type EditorView } from "@milkdown/kit/prose/view";
import { replaceAll } from "@milkdown/kit/utils";
import { caretOf, pointOf, scrollToPlace, type Caret } from "./caret";
import { addressIn, addressInLink, addressOf, idIn, nameOf, pageOf, saysAddress, unfinishedLink } from "./note-links";
import { colorTags, unfinishedTag } from "./tags";

/** A paragraph that wrote nothing gets an empty list of children, not none. Without one, an empty task cannot be saved. */
const emptyParagraph = paragraphSchema.extendSchema((prev) => (ctx) => {
  const schema = prev(ctx);
  const { match, runner } = schema.toMarkdown;

  return {
    ...schema,
    toMarkdown: {
      match,
      runner: (state, node) => {
        runner(state, node);
        const written = state.top()?.children?.at(-1);
        if (written) written.children ??= [];
      },
    },
  };
});

/**
 * The editor hides an address it does not know, and reads the links back from the page when one is pasted or typed in. So
 * a link to a note leads to its page, and keeps its address in data-href.
 */
const linkToNote = linkSchema.extendSchema((prev) => (ctx) => {
  const schema = prev(ctx);

  return {
    ...schema,
    parseDOM: [
      {
        tag: "a[data-href]",
        getAttrs: (dom) => {
          const href = dom.dataset.href;
          return pageOf(href) ? { href, title: dom.getAttribute("title") } : false;
        },
      },
      ...schema.parseDOM!,
    ],
    toDOM: (mark, inline) => {
      const { href, title } = mark.attrs;
      const page = pageOf(href);
      return page ? ["a", { href: page, title, "data-href": href }] : schema.toDOM!(mark, inline);
    },
  };
});

// An empty paragraph would be saved as <br />, and the id of a heading is of no use here. The rules for typed marks eat the
// characters of 2 * 3 * 4 and of user_name.
const unused = new Set(
  [
    remarkPreserveEmptyLinePlugin,
    syncHeadingIdPlugin,
    emphasisStarInputRule,
    emphasisUnderscoreInputRule,
    strongInputRule,
    strikethroughInputRule,
  ].flat(),
);

let locked = false;
/** The paragraphs, lists and other blocks of the markdown that was opened. */
let opened = new Set<string>();
let onChange: ((content: string) => void) | undefined;
const watchers = new Set<() => void>();

/** What is typed of a tag or of a link to a note, without the # or the [[, and the place of those in the document. */
export type Typed = { from: number; text: string };
/** Both, for a # in what may be the title of a note. */
let typed: { tag?: Typed; note?: Typed } | undefined;
let onKey: ((event: KeyboardEvent) => boolean) | undefined;

/** A link in the text: its place in the document, where it leads and its words. */
export type TextLink = { from: number; to: number; href: string; words: string };
/** The link that was pressed last, until something is typed or the caret leaves it. */
let pressed: TextLink | undefined;
let titleOf: ((id: string) => string | undefined) | undefined;

/**
 * One editor for the whole page, made before the first render. Making one takes a moment, and iOS shows the keyboard
 * only if the text gets the focus at once, while the press is being handled.
 */
const editor = await Editor.make()
  .config((ctx) => {
    // Out of the page until a text is opened.
    ctx.set(rootCtx, document.createElement("div"));
    // What was not edited is saved as it was written, so the history shows only the edit.
    ctx.set(preserveSourceCtx, true);
    ctx.set(remarkGFMPlugin.options.key, { tablePipeAlign: false });
    ctx.update(remarkStringifyOptionsCtx, (options) => ({
      ...options,
      bullet: "-" as const,
      rule: "-" as const,
      handlers: {
        ...options.handlers,
        // A # right before a letter is never a heading, and a line of tags would be escaped and cleaned after every key.
        text: (...args) => options.handlers!.text!(...args).replace(/^\\#(?=[\p{L}\p{N}])/gmu, "#"),
      },
    }));
    ctx.set(editorViewOptionsCtx, {
      attributes: { class: "note-text", "aria-label": "Note", "aria-multiline": "true", spellcheck: "false" },
      // As it is seen, and not as markdown.
      clipboardTextSerializer: () => getSelection()!.toString(),
      // The header stands over the top of the page.
      scrollThreshold: { top: 60, right: 0, bottom: 0, left: 0 },
      scrollMargin: { top: 70, right: 5, bottom: 5, left: 5 },
      handleKeyDown: (_, event) => {
        const taken = onKey?.(event) ?? false;
        // Or Escape would also finish the edit.
        if (taken) event.stopPropagation();
        return taken;
      },
      handleClick: (view, _, event) => {
        const link = (event.target as Element).closest("a");
        // Not by the place of the press: at the edge of two links that would be the other one.
        press(link ? linkAt(view.posAtDOM(link, 0)) : undefined);
        return false;
      },
      decorations: ({ doc }) => markPieces(doc),
      // Before the editor reads the pasted text as markdown.
      handlePaste: (_, event) => pasteLink(event.clipboardData?.getData("text/plain") ?? ""),
      dispatchTransaction(this: EditorView, tr) {
        // What is typed while the editor closes would be lost.
        if (locked && tr.docChanged) return;

        if (!this.composing) keepCoding(tr, this.state);
        const moved = !tr.selection.eq(this.state.selection);
        this.updateState(this.state.apply(tr));
        // Moving the caret to a tag or a [[ is not typing it.
        if (moved) {
          typed = undefined;
          if (!tr.selection.empty || linkAt(tr.selection.head)?.from !== pressed?.from) pressed = undefined;
        }
        if (tr.docChanged) {
          pressed = undefined;
          typed = findTyped();
          colorTags(view.dom);
          onChange?.(readText());
        }
        watchers.forEach((watcher) => watcher());
      },
    });
  })
  .use([...commonmark, ...gfm].filter((plugin) => !unused.has(plugin)))
  // Before the keys of the lists, but after the rules for what is typed, as ``` and Enter.
  .config((ctx) => void ctx.get(keymapCtx).add({ key: "Enter", priority: 60, onRun: () => splitItem }))
  .use(emptyParagraph)
  .use(linkToNote)
  .use([taskCheckboxPlugin, clipboard, history, trailing].flat())
  .create();

const view = editor.ctx.get(editorViewCtx);

/**
 * Code ends where it ends: what is typed after it is plain text. So the editor forgets after one letter that code was
 * switched on. This keeps it on, until it is switched off, the caret moves or a new paragraph starts. Not while an
 * input method composes a word, which this would cut short.
 */
function keepCoding(tr: Transaction, { schema, selection, storedMarks }: EditorState) {
  if (!tr.docChanged || tr.storedMarksSet || !storedMarks || !schema.marks.inlineCode.isInSet(storedMarks)) return;

  if (tr.selection.$from.start() === tr.mapping.map(selection.$from.start(), -1)) tr.setStoredMarks(storedMarks);
}

/**
 * Enter in a list item, as the editor does it, but a new empty item is never a done task. At the start or in the middle
 * of a done task both parts stay done, so an empty done one can be left above.
 */
function splitItem(state: EditorState, dispatch?: (tr: Transaction) => void, view?: EditorView): boolean {
  if (state.selection.$from.parent.type.spec.code) return false;

  const split = editor.ctx.get(commandsCtx).get(splitListItemCommand.key)();
  const uncheck = (tr: Transaction) => {
    const { $from } = tr.selection;
    if ($from.parent.content.size === 0 && $from.node(-1).attrs.checked) tr.setNodeAttribute($from.before(-1), "checked", false);
    dispatch?.(tr);
  };
  return split(state, dispatch && uncheck, view);
}

/** The innermost list item around a place, and where it starts. */
function itemAt(doc: Node, place: number) {
  const $place = doc.resolve(place);
  for (let depth = $place.depth; depth > 0; depth--) {
    if ($place.node(depth).type.name === "list_item") return { at: $place.before(depth), node: $place.node(depth) };
  }
}

/** A paragraph, heading or code block, and where its text starts. */
type Block = { start: number; node: Node };

/** The blocks of text at the caret or in the selection, which in a table can be of several cells. */
function textBlocks(): Block[] {
  const { doc, selection } = view.state;
  const blocks: Block[] = [];
  for (const { $from, $to } of selection.ranges) {
    doc.nodesBetween($from.pos, $to.pos, (node, pos) => {
      if (!node.isTextblock) return;

      // A selection that starts at the very end of a block, or ends at its very start, has nothing of it.
      if (selection.empty || ($from.pos < pos + node.nodeSize - 1 && pos + 1 < $to.pos)) blocks.push({ start: pos + 1, node });
      return false;
    });
  }
  return blocks;
}

/** Where the text starts of the blocks that are or can be in a list. */
function blocksHere(): number[] {
  const { doc, schema } = view.state;
  const blocks = textBlocks().filter(({ node }) => !node.type.spec.code);
  const listable = ({ start }: Block) => {
    const $start = doc.resolve(start);
    // There is no list in a cell of a table.
    return itemAt(doc, start) || $start.node(-1).canReplaceWith($start.index(-1), $start.indexAfter(-1), schema.nodes.bullet_list);
  };
  // The empty line that the editor adds after a list is not part of what was selected.
  return blocks
    .filter(listable)
    .filter(({ start, node }, _, all) => all.length === 1 || node.content.size > 0 || itemAt(doc, start))
    .map(({ start }) => start);
}

const isTask = (start: number) => itemAt(view.state.doc, start)?.node.attrs.checked != null;

/** Takes the item around `place` one level out of its list, as the list button does. Returns whether it could. */
function liftItem(tr: Transaction, place: number): boolean {
  const there = EditorState.create({ doc: tr.doc, selection: TextSelection.create(tr.doc, place) });
  return liftListItem(there.schema.nodes.list_item)(there, (lifted) => lifted.steps.forEach((step) => tr.step(step)));
}

/** Makes one list of two of the same kind that meet at `seam`. */
function joinLists(tr: Transaction, seam: number) {
  const { nodeBefore, nodeAfter } = tr.doc.resolve(seam);
  if (nodeBefore?.type.name.endsWith("_list") && nodeAfter?.type === nodeBefore.type && canJoin(tr.doc, seam)) tr.join(seam);
}

/** Puts the block in a task of its own, and in one list with the lists right before and after it. */
function wrapInTask(tr: Transaction, place: number) {
  const { bullet_list, list_item, paragraph } = view.state.schema.nodes;
  // A list item starts with a paragraph, so a heading becomes one first.
  if (tr.doc.resolve(place).parent.type !== paragraph) tr.setNodeMarkup(place - 1, paragraph);
  const range = tr.doc.resolve(place).blockRange()!;
  tr.wrap(range, [{ type: bullet_list }, { type: list_item, attrs: { checked: false, spread: false } }]);
  const end = range.start + tr.doc.nodeAt(range.start)!.nodeSize;
  // The end first, as joining the start moves it.
  joinLists(tr, end);
  joinLists(tr, range.start);
}

/** Makes a paragraph of the heading. One that an item starts with has an empty paragraph before it, which goes. */
function dropHeading(tr: Transaction, start: number) {
  const $start = tr.doc.resolve(start);
  const [at, around] = [$start.before(), $start.node(-1)];
  tr.setNodeMarkup(at, view.state.schema.nodes.paragraph);
  if (around.type.name === "list_item" && $start.index(-1) === 1 && around.firstChild!.content.size === 0) tr.delete($start.start(-1), at);
}

/** An item that starts with a heading starts with an empty paragraph, and a task of that is saved as no task. So it gets the text of the heading. */
function startWithText(tr: Transaction, item: number) {
  const [first, second] = tr.doc.nodeAt(item)!.children;
  // Inside the heading, after the empty paragraph.
  if (first.content.size === 0 && second?.type === view.state.schema.nodes.heading) dropHeading(tr, item + 1 + first.nodeSize + 1);
}

/**
 * Makes tasks of the blocks at the caret or in the selection, in one step. If they all are tasks, their items leave
 * their lists as the list button does it: a nested one goes one level out, and is an ordinary item there.
 */
function toggleTasks() {
  view.focus();
  const { doc } = view.state;
  const blocks = blocksHere();
  if (blocks.length === 0) return;

  const tr = view.state.tr;
  const items = [...new Set(blocks.flatMap((start) => itemAt(doc, start)?.at ?? []))];
  if (blocks.every(isTask)) {
    // From the end, so that a nested item leaves before the one around it.
    for (const item of items.reverse()) {
      // Inside its first paragraph.
      const place = tr.mapping.map(item + 2);
      tr.setNodeAttribute(itemAt(tr.doc, place)!.at, "checked", null);
      liftItem(tr, place);
    }
  } else {
    // From the end, so that the items before stay at their places.
    for (const item of [...items].reverse()) {
      if (doc.nodeAt(item)!.attrs.checked == null) tr.setNodeAttribute(item, "checked", false);
      startWithText(tr, item);
    }
    for (const start of blocks.filter((start) => !itemAt(doc, start)).reverse()) wrapInTask(tr, tr.mapping.map(start));
  }
  if (tr.docChanged) view.dispatch(closeHistory(tr).scrollIntoView());
}

/** Makes plain list items of the tasks at the caret or in the selection. Without a task, takes the text out of its list or puts it in one. */
function toggleList() {
  view.focus();
  const { doc, schema, tr } = view.state;
  const tasks = blocksHere().filter(isTask);
  for (const start of tasks) tr.setNodeAttribute(itemAt(doc, start)!.at, "checked", null);
  if (tasks.length > 0) return view.dispatch(closeHistory(tr).scrollIntoView());

  const { bullet_list, list_item, paragraph } = schema.nodes;
  if (!run(liftListItem(list_item))) run(setBlockType(paragraph), wrapInList(bullet_list));
}

/** Makes one code block of the blocks at the caret or in the selection, or plain text again of code. */
function toggleCodeBlock() {
  view.focus();
  const blocks = textBlocks();
  // Empty lines at the end are not part of what was selected, such as the one the editor adds.
  while (blocks.length > 1 && blocks.at(-1)!.node.content.size === 0) blocks.pop();
  if (blocks.length === 0) return;

  const tr = blocks.every(({ node }) => node.type.spec.code) ? fromCode(blocks) : toCode(blocks);
  if (tr) view.dispatch(closeHistory(tr).scrollIntoView());
}

/** One code block with a line or more for each block. Nothing, if that would lose something of what is selected. */
function toCode(blocks: Block[]): Transaction | undefined {
  const { schema, selection, tr } = view.state;
  const { code_block, hardbreak } = schema.nodes;

  // The text stays at its places when its item leaves a list, all the way out. The last first, as for tasks.
  for (const { start } of [...blocks].reverse()) {
    while (itemAt(tr.doc, tr.mapping.map(start))) if (!liftItem(tr, tr.mapping.map(start))) return;
  }

  const { doc } = tr;
  const first = doc.resolve(tr.mapping.map(blocks[0].start));
  const last = doc.resolve(tr.mapping.map(blocks.at(-1)!.start));
  if (first.start(-1) !== last.start(-1)) return;

  const container = first.node(-1);
  const [from, to] = [first.index(-1), last.indexAfter(-1)];
  // A rule, a table and an image have no text to keep.
  const isText = (block: Node) => block.isTextblock && block.children.every((inline) => inline.isText || inline.type === hardbreak);
  if (!container.children.slice(from, to).every(isText) || !container.canReplaceWith(from, to, code_block)) return;

  /** The text of the blocks up to a place, as it is in the code. */
  const textTo = (place: number) => doc.textBetween(first.pos, place, "\n", "\n");
  const text = textTo(last.end());
  const at = first.before();
  const [anchor, head] = [selection.anchor, selection.head].map((place) => at + 1 + Math.min(textTo(tr.mapping.map(place)).length, text.length));

  tr.replaceWith(at, last.after(), code_block.create(null, text ? schema.text(text) : null));
  // What is left of a split list is one list again. Lists that were apart stay so: the place between them was in none.
  const next = tr.doc.resolve(at + tr.doc.nodeAt(at)!.nodeSize);
  if (next.nodeAfter) {
    const seam = next.pos + next.nodeAfter.nodeSize;
    if (view.state.doc.resolve(tr.mapping.invert().map(seam)).depth > first.depth - 1) joinLists(tr, seam);
  }
  return tr.setSelection(TextSelection.create(tr.doc, anchor, head));
}

/** A paragraph for every line of code that is not empty. */
function fromCode(blocks: Block[]): Transaction {
  const { schema, selection, tr } = view.state;
  const { paragraph } = schema.nodes;
  const { head } = selection;
  let caret = blocks[0].start;
  for (const { start, node } of blocks) {
    const at = tr.mapping.map(start - 1);
    const paragraphs: Node[] = [];
    let size = 0;
    let lineStart = start;
    // From an empty line the caret goes to the first paragraph.
    if (head >= start && head <= start + node.content.size) caret = at + 1;
    for (const line of node.textContent.split("\n")) {
      if (line.trim()) {
        if (head >= lineStart && head <= lineStart + line.length) caret = at + size + 1 + head - lineStart;
        paragraphs.push(paragraph.create(null, schema.text(line)));
        size += line.length + 2;
      }
      lineStart += line.length + 1;
    }
    tr.replaceWith(at, at + node.nodeSize, paragraphs.length > 0 ? paragraphs : paragraph.create());
  }
  return tr.setSelection(TextSelection.near(tr.doc.resolve(caret)));
}

/** Makes plain text of the selection, or of the whole block at the caret: no marks and no headings. Links and lists stay. What is typed next is plain. */
function clearFormats() {
  view.focus();
  const { schema, selection } = view.state;
  const { $from, empty, ranges } = selection;
  const { emphasis, strong, strike_through, inlineCode } = schema.marks;
  const cleared = [emphasis, strong, strike_through, inlineCode];
  const tr = view.state.tr;
  for (const range of ranges) {
    const [from, to] = empty ? [$from.start(), $from.end()] : [range.$from.pos, range.$to.pos];
    for (const mark of cleared) tr.removeMark(from, to, mark);
  }
  // From the end, so that the headings before stay at their places.
  for (const { start, node } of textBlocks().reverse()) if (node.type === schema.nodes.heading) dropHeading(tr, start);
  tr.setStoredMarks(tr.selection.$from.marks().filter((mark) => !cleared.includes(mark.type)));
  view.dispatch(closeHistory(tr));
}

/** The markdown of the text. */
const readText = () => dropEscapes(editor.ctx.get(documentSerializerCtx)(view.state.doc, markdownSourceKey.getState(view.state)));

const parse = (markdown: string) => editor.ctx.get(remarkCtx).parse(markdown);

/** What the markdown says, to compare two ways to write it. */
const meaning = (markdown: string, tree = parse(markdown)) => JSON.stringify(tree, (key, value) => (key === "position" ? undefined : value));

/** Where the blocks of a parsed markdown start and end. */
const blocksOf = (tree: ReturnType<typeof parse>) => tree.children.map(({ position }) => [position!.start.offset!, position!.end.offset!] as const);

const escape = /\\([!-/:-@[-`{-~])/g;

/**
 * Takes out the backslashes that change nothing. The writer puts one before every character that could mean something in
 * markdown, and agents would read them all. Only the blocks that were edited are cleaned: the others stay as they were.
 */
function dropEscapes(markdown: string): string {
  if (markdown.search(escape) === -1) return markdown;

  const tree = parse(markdown);
  let clean = "";
  let done = 0;
  for (const [start, end] of blocksOf(tree)) {
    const block = markdown.slice(start, end);
    clean += markdown.slice(done, start) + (opened.has(block) ? block : dropFromBlock(block));
    done = end;
  }
  clean += markdown.slice(done);

  // A block can read differently among the others, as [^1] does next to a footnote.
  return clean === markdown || meaning(clean) === meaning(markdown, tree) ? clean : markdown;
}

function dropFromBlock(block: string): string {
  const escapes = [...block.matchAll(escape)];
  if (escapes.length === 0) return block;

  const same = meaning(block);
  const bare = block.replace(escape, "$1");
  if (meaning(bare) === same) return bare;

  // From the end, so that the places before stay right.
  return escapes.reduceRight((text, { index }) => {
    const without = text.slice(0, index) + text.slice(index + 1);
    return meaning(without) === same ? without : text;
  }, block);
}

/** Shows the markdown in `parent`, with a new undo history. `title` knows the notes that are linked. Returns what takes it away. */
export function openText(parent: HTMLElement, content: string, change: (content: string) => void, title: (id: string) => string | undefined) {
  editor.action(replaceAll(content, true));
  opened = new Set(blocksOf(parse(content)).map(([start, end]) => content.slice(start, end)));
  parent.append(view.dom);
  const dropColor = colorTags(view.dom);
  typed = undefined;
  pressed = undefined;
  locked = false;
  onChange = change;
  titleOf = title;

  return () => {
    onChange = undefined;
    titleOf = undefined;
    typed = undefined;
    dropColor();
    view.dom.remove();
  };
}

/**
 * Puts the caret where it was in the text that was read, or at the end, and gives the text the focus. The end is over the
 * last line if that is `tags`, those a new note was opened with, and in a line of its own if there is no other.
 */
export function placeCaret(caret?: Caret, tags?: string) {
  const { doc, schema, tr } = view.state;
  const point = caret && pointOf(view.dom, caret);
  const last = doc.lastChild!;
  const overTags = tags && last.textContent === tags;
  if (overTags && doc.childCount === 1) tr.insert(0, schema.nodes.paragraph.create());
  const end = overTags ? Selection.near(tr.doc.resolve(tr.doc.content.size - last.nodeSize), -1) : Selection.atEnd(doc);
  const selection = point ? Selection.near(doc.resolve(view.posAtDOM(point.node, point.offset))) : end;
  // What the editor adds to the text by itself, as a line after a list, is not for the person to undo.
  tr.setMeta("addToHistory", false);
  view.dispatch(tr.setSelection(selection));
  view.focus();
  if (caret) scrollToPlace(view.dom, caret);
}

/** Gives the text the focus back, with the caret after `match`, or with the selection that it had. */
export function returnToText(match?: Range) {
  if (match) view.dispatch(view.state.tr.setSelection(Selection.near(view.state.doc.resolve(view.posAtDOM(match.endContainer, match.endOffset)), -1)));
  view.focus();
}

/** Where the caret is, to show the same place when the note is read again. */
export function caretInText() {
  const { node, offset } = view.domAtPos(view.state.selection.head);
  return caretOf(view.dom, node, offset);
}

/** Stops the typing while the text is saved, or lets it go on. The text keeps the focus, so a phone keeps its keyboard. */
export function lockText(lock: boolean) {
  locked = lock;
}

/** What the buttons do to the text at the caret. A second press takes it back. */
export const format = {
  bold: () => run(toggleMark(view.state.schema.marks.strong)),
  code: () => run(toggleMark(view.state.schema.marks.inlineCode)),
  italic: () => run(toggleMark(view.state.schema.marks.emphasis)),
  strike: () => run(toggleMark(view.state.schema.marks.strike_through)),
  todo: toggleTasks,
  codeBlock: toggleCodeBlock,
  clear: clearFormats,
  undo: () => {
    view.focus();
    undo(view.state, view.dispatch);
  },
  heading: (level: number) => {
    const { heading, list_item, paragraph } = view.state.schema.nodes;
    const { parent } = view.state.selection.$from;
    const same = parent.type === heading && parent.attrs.level === level;
    // A list item cannot be a heading, so it leaves the list first.
    run(liftListItem(list_item), setBlockType(same ? paragraph : heading, { level }));
  },
  list: toggleList,
};

/** Calls back after every change of the text or the caret. Returns what stops it. */
export function watchText(watcher: () => void) {
  watchers.add(watcher);
  return () => void watchers.delete(watcher);
}

/** Whether there is a change to take back. */
export const canUndo = () => undoDepth(view.state) > 0;

/** The element that has the focus while the text is edited. */
export const textBox: HTMLElement = view.dom;

/** The tag or the link to a note at the caret, if it is being typed. */
export const typedHere = () => typed;

function findTyped(): typeof typed {
  const { doc, schema, selection } = view.state;
  const { $from, empty } = selection;
  const { parent, parentOffset } = $from;
  if (!empty || parent.type.spec.code) return;

  const before = parent.textBetween(0, parentOffset, undefined, "\n");
  // In the middle of a word no tag is being finished.
  const inWord = /^[\p{L}\p{M}\p{N}_-]/u.test(parent.textBetween(parentOffset, parent.content.size, undefined, " "));
  const find = (unfinished: RegExp, ...without: MarkType[]): Typed | undefined => {
    const found = before.match(unfinished);
    if (!found) return;

    const from = $from.pos - found[0].length;
    return without.some((mark) => doc.rangeHasMark(from, $from.pos, mark)) ? undefined : { from, text: found[1] };
  };
  const { inlineCode, link } = schema.marks;
  const tag = inWord ? undefined : find(unfinishedTag, inlineCode);
  const note = find(unfinishedLink, inlineCode, link);
  return tag || note ? { tag, note } : undefined;
}

/** Puts the tag in the place of the one being typed, and a space after it. */
export function completeTag(tag: string) {
  if (!typed?.tag) return;

  const { tr, selection } = view.state;
  const { parent, parentOffset, pos } = selection.$from;
  const spaced = parent.textBetween(parentOffset, parent.content.size, undefined, "-").startsWith(" ");
  view.dispatch(tr.insertText(`${tag} `, typed.tag.from + 1, spaced ? pos + 1 : pos).scrollIntoView());
  view.focus();
}

/** Puts a link to the note in the place of the one being typed. */
export function completeLink(note: { id: string; title: string }) {
  if (!typed?.note) return;

  view.dispatch(withLink(typed.note.from, view.state.selection.from, addressOf(note.id), nameOf(note)).scrollIntoView());
  view.focus();
}

/** Puts a link with these words in the place of a text, with the caret after it. It looks as the text there does. */
function withLink(from: number, to: number, href: string, words: string): Transaction {
  const { doc, schema, tr } = view.state;
  const $from = doc.resolve(from);
  const marks = to > from && $from.nodeAfter ? $from.nodeAfter.marks : $from.marks();
  tr.replaceWith(from, to, schema.text(words, schema.marks.link.create({ href }).addToSet(marks)));
  return tr.setSelection(TextSelection.create(tr.doc, from + words.length));
}

/** A link with bold words is several elements in the editor. Marks all but the last, as the link has one arrow, at its end. */
function markPieces(doc: Node) {
  const pieces: Decoration[] = [];
  doc.descendants((node, place, parent, index) => {
    const link = doc.type.schema.marks.link.isInSet(node.marks);
    const next = parent?.maybeChild(index + 1);
    if (link && next && link.isInSet(next.marks)) pieces.push(Decoration.inline(place, place + node.nodeSize, { class: "link-goes-on" }));
  });
  return DecorationSet.create(doc, pieces);
}

/** The link that a place is in, or at the edge of. */
function linkAt(place: number): TextLink | undefined {
  const { doc, schema } = view.state;
  const range = getMarkRange(doc.resolve(place), schema.marks.link);
  return range && { from: range.from, to: range.to, href: range.mark.attrs.href, words: doc.textBetween(range.from, range.to) };
}

export const pressedLink = () => pressed;

function press(link?: TextLink) {
  pressed = link;
  watchers.forEach((watcher) => watcher());
}

export const leaveLink = () => press();

/** The link that was pressed, or that the caret or the selection is inside. */
export function linkHere(): TextLink | undefined {
  if (pressed) return pressed;

  const { empty, from, to } = view.state.selection;
  const link = linkAt(from);
  // What is typed at the edge of a link is not in it.
  return link && (empty ? link.from < from && from < link.to : to <= link.to) ? link : undefined;
}

export const canLink = () => !view.state.selection.$from.parent.type.spec.code;

/** Sends the link here to another address, or makes one of the selected words. Where there are none, or with `rename`, it gets `words`. */
export function setLink(href: string, words: string, rename = false) {
  const here = linkHere();
  const { selection, schema } = view.state;
  const link = schema.marks.link.create({ href });
  let tr = view.state.tr;
  if (here ? rename : selection.empty) {
    const { from, to } = here ?? selection;
    tr = withLink(from, to, href, words);
  } else if (here) {
    tr.addMark(here.from, here.to, link);
  } else {
    for (const { $from, $to } of selection.ranges) tr.addMark($from.pos, $to.pos, link);
    tr.setSelection(Selection.near(tr.doc.resolve(selection.to), -1));
  }
  view.dispatch(closeHistory(tr).scrollIntoView());
  view.focus();
}

/** Leaves only the words of the link here. */
export function removeLink() {
  const here = linkHere();
  if (!here) return;

  view.dispatch(closeHistory(view.state.tr.removeMark(here.from, here.to, view.state.schema.marks.link)));
  view.focus();
}

/**
 * An address pasted over words makes a link of them. That of a note, pasted between words, becomes a link with its title,
 * and after [[ it takes the place of the brackets. Returns whether it did any of that.
 */
function pasteLink(text: string): boolean {
  const bare = addressIn(text);
  const href = bare ?? addressInLink(text);
  const { doc, selection, schema } = view.state;
  const { $from, $to, empty, from, to } = selection;
  if (!href || !canLink()) return false;

  const id = idIn(href);
  const title = id && titleOf?.(id);
  const name = id && title !== undefined ? nameOf({ id, title }) : undefined;
  if (!empty) {
    const words = doc.textBetween(from, to);
    // An address pasted over another one takes its place.
    if (!(selection instanceof TextSelection) || !$from.sameParent($to) || !words.trim() || addressIn(words)) return false;

    const here = linkHere();
    setLink(href, name ?? href, here && saysAddress(here.words, here.href));
    return true;
  }

  // After [[ also a link in markdown is taken, which the editor would put behind the brackets.
  const at = typed?.note?.text === "" ? typed.note.from : bare ? from : undefined;
  if (name === undefined || at === undefined || schema.marks.inlineCode.isInSet($from.marks())) return false;

  view.dispatch(closeHistory(withLink(at, from, href, name)).scrollIntoView());
  return true;
}

/** Where a place in the document is in the window. */
export const whereIs = (place: number) => view.coordsAtPos(place);

/** Gives the keys pressed in the text to `handler` first. It returns whether it took the key. Returns what stops it. */
export function takeKeys(handler: (event: KeyboardEvent) => boolean) {
  onKey = handler;
  return () => {
    onKey = undefined;
  };
}

/** Takes only Escape, for what it closes over the text. The other keys are typed. */
export const takeEscape = (close: () => void) =>
  takeKeys((event) => {
    if (event.key !== "Escape") return false;

    close();
    return true;
  });

/** The formats of the text at the caret, or of the selected text, in one line. */
export function formatsHere(): string {
  const { doc, schema, selection, storedMarks } = view.state;
  const { $from, empty, ranges } = selection;
  const blocks = blocksHere();
  const inText = textBlocks();
  const { strong, emphasis, strike_through, inlineCode } = schema.marks;
  const has = (mark: MarkType) => (empty ? mark.isInSet(storedMarks ?? $from.marks()) : ranges.some((range) => doc.rangeHasMark(range.$from.pos, range.$to.pos, mark)));

  return [
    $from.parent.type.name === "heading" && `heading${$from.parent.attrs.level}`,
    // A task is an item of a list too, but only the button of the to-dos is on for it.
    $from.node(-1)?.type.name === "list_item" && !inText.some(({ start }) => isTask(start)) && "list",
    linkHere() && "link",
    has(strong) && "bold",
    has(inlineCode) && "code",
    has(emphasis) && "italic",
    has(strike_through) && "strike",
    blocks.length > 0 && blocks.every(isTask) && "todo",
    inText.length > 0 && inText.every(({ node }) => node.type.spec.code) && "codeblock",
  ]
    .filter(Boolean)
    .join(" ");
}

/** Runs the commands in turn. Returns whether the last one had something to do. */
function run(...commands: Command[]): boolean {
  view.focus();
  return commands.map((command) => !view.state.selection.$from.parent.type.spec.code && command(view.state, view.dispatch)).at(-1)!;
}
