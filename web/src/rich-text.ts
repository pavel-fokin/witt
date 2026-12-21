import {
  documentSerializerCtx,
  Editor,
  editorViewCtx,
  editorViewOptionsCtx,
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
  strongInputRule,
  syncHeadingIdPlugin,
} from "@milkdown/kit/preset/commonmark";
import { gfm, remarkGFMPlugin, strikethroughInputRule, taskCheckboxPlugin } from "@milkdown/kit/preset/gfm";
import { setBlockType, toggleMark } from "@milkdown/kit/prose/commands";
import type { MarkType } from "@milkdown/kit/prose/model";
import { liftListItem, wrapInList } from "@milkdown/kit/prose/schema-list";
import { Selection, TextSelection, type Command, type EditorState, type Transaction } from "@milkdown/kit/prose/state";
import type { EditorView } from "@milkdown/kit/prose/view";
import { replaceAll } from "@milkdown/kit/utils";
import { caretOf, pointOf, scrollToPlace, type Caret } from "./caret";
import { addressOf, linkText, pageOf, unfinishedLink } from "./note-links";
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
      dispatchTransaction(this: EditorView, tr) {
        // What is typed while the editor closes would be lost.
        if (locked && tr.docChanged) return;

        if (!this.composing) keepCoding(tr, this.state);
        const moved = !tr.selection.eq(this.state.selection);
        this.updateState(this.state.apply(tr));
        // Moving the caret to a tag or a [[ is not typing it.
        if (moved) typed = undefined;
        if (tr.docChanged) {
          typed = findTyped();
          colorTags(view.dom);
          onChange?.(readText());
        }
        watchers.forEach((watcher) => watcher());
      },
    });
  })
  .use([...commonmark, ...gfm].filter((plugin) => !unused.has(plugin)))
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

/** Shows the markdown in `parent`, with a new undo history. Returns what takes it away. */
export function openText(parent: HTMLElement, content: string, change: (content: string) => void) {
  editor.action(replaceAll(content, true));
  opened = new Set(blocksOf(parse(content)).map(([start, end]) => content.slice(start, end)));
  parent.append(view.dom);
  const dropColor = colorTags(view.dom);
  typed = undefined;
  locked = false;
  onChange = change;

  return () => {
    onChange = undefined;
    typed = undefined;
    dropColor();
    view.dom.remove();
  };
}

/** Puts the caret or the selection where it was in the text that was read, or at the end, and gives the text the focus. */
export function placeCaret(caret?: Caret) {
  const { doc, tr } = view.state;
  const resolve = (place?: Caret) => {
    const point = place && pointOf(view.dom, place);
    return point && doc.resolve(view.posAtDOM(point.node, point.offset));
  };
  const head = resolve(caret);
  // What the editor adds to the text by itself, as a line after a list, is not for the person to undo.
  tr.setMeta("addToHistory", false);
  view.dispatch(tr.setSelection(head ? TextSelection.between(resolve(caret?.anchor) ?? head, head) : Selection.atEnd(doc)));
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
  heading: (level: number) => {
    const { heading, list_item, paragraph } = view.state.schema.nodes;
    const { parent } = view.state.selection.$from;
    const same = parent.type === heading && parent.attrs.level === level;
    // A list item cannot be a heading, so it leaves the list first.
    run(liftListItem(list_item), setBlockType(same ? paragraph : heading, { level }));
  },
  list: () => {
    const { bullet_list, list_item, paragraph } = view.state.schema.nodes;
    if (!run(liftListItem(list_item))) run(setBlockType(paragraph), wrapInList(bullet_list));
  },
};

/** Calls back after every change of the text or the caret. Returns what stops it. */
export function watchText(watcher: () => void) {
  watchers.add(watcher);
  return () => void watchers.delete(watcher);
}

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
export function completeLink({ id, title }: { id: string; title: string }) {
  if (!typed?.note) return;

  const { tr, schema, selection } = view.state;
  const { pos } = selection.$from;
  const link = schema.marks.link.create({ href: addressOf(id) });
  const text = schema.text(linkText(title) || id, link.addToSet(selection.$from.marks()));
  view.dispatch(tr.replaceWith(typed.note.from, pos, text).scrollIntoView());
  view.focus();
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

/** The formats of the text at the caret, or of the selected text, in one line. */
export function formatsHere(): string {
  const { doc, schema, selection, storedMarks } = view.state;
  const { $from, from, to, empty } = selection;
  const { strong, inlineCode } = schema.marks;
  const has = (mark: MarkType) => (empty ? mark.isInSet(storedMarks ?? $from.marks()) : doc.rangeHasMark(from, to, mark));

  return [
    $from.parent.type.name === "heading" && `heading${$from.parent.attrs.level}`,
    $from.node(-1)?.type.name === "list_item" && "list",
    has(strong) && "bold",
    has(inlineCode) && "code",
  ]
    .filter(Boolean)
    .join(" ");
}

/** Runs the commands in turn. Returns whether the last one had something to do. */
function run(...commands: Command[]): boolean {
  view.focus();
  return commands.map((command) => !view.state.selection.$from.parent.type.spec.code && command(view.state, view.dispatch)).at(-1)!;
}
