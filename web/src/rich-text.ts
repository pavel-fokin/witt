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
  sourceParserCtx,
} from "@milkdown/kit/core";
import { clipboard } from "@milkdown/kit/plugin/clipboard";
import { history } from "@milkdown/kit/plugin/history";
import { trailing } from "@milkdown/kit/plugin/trailing";
import { commonmark, linkSchema, paragraphSchema, remarkPreserveEmptyLinePlugin, syncHeadingIdPlugin } from "@milkdown/kit/preset/commonmark";
import { gfm, remarkGFMPlugin, taskCheckboxPlugin } from "@milkdown/kit/preset/gfm";
import { InputRule } from "@milkdown/kit/prose/inputrules";
import { EditorState, Plugin, Selection, type Transaction } from "@milkdown/kit/prose/state";
import type { EditorView } from "@milkdown/kit/prose/view";
import { $inputRule, $prose } from "@milkdown/kit/utils";
import { caretOf, pointOf, scrollToPlace, type Caret } from "./caret";

/** `[text](address)` becomes a link when its last bracket is typed, as `**text**` becomes bold. */
const typedLink = $inputRule(
  (ctx) =>
    new InputRule(/(?<!!)\[([^[\]]+)\]\((\S+)\)$/, (state, [, text, href], start, end) =>
      state.tr.replaceWith(start, end, state.schema.text(text, [linkSchema.type(ctx).create({ href })])),
    ),
);

/** The links of the addresses in the text. One that is being typed is left for later, unless `all` are asked for; one that is being edited still leads where it says. */
function linkAddresses(state: EditorState, { all = false, edited = false }): Transaction | null {
  const { link } = state.schema.marks;
  const { tr, selection } = state;

  state.doc.descendants((block, start) => {
    if (!block.isTextblock) return;
    if (block.type.spec.code) return false;

    // A node that is not text takes one place, as the character that stands for it here.
    const text = block.textBetween(0, block.content.size, undefined, "\ufffc");
    for (const match of text.matchAll(/(https?:\/\/[^\s\ufffc]*[\p{L}\p{N}/])[^\s\ufffc]*/gu)) {
      const [word, href] = match;
      const from = start + 1 + match.index;
      const to = from + href.length;
      const touched = selection.from <= from + word.length && selection.to >= from;

      let linked = false;
      let exact = true;
      let code = false;
      state.doc.nodesBetween(from, to, (node) => {
        if (!node.isText) return;
        const mark = link.isInSet(node.marks);
        linked ||= mark !== undefined;
        exact &&= mark?.attrs.href === href;
        code ||= node.marks.some((mark) => mark.type.spec.code);
      });

      if (code || exact) continue;
      if (linked ? edited && touched : all || !touched) tr.addMark(from, to, link.create({ href }));
    }
  });

  return tr.docChanged ? tr : null;
}

const typedAddresses = $prose(
  () => new Plugin({ appendTransaction: (steps, _, state) => linkAddresses(state, { edited: steps.some((step) => step.docChanged) }) }),
);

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

// An empty paragraph would be saved as <br />, and the id of a heading is of no use here.
const unused = new Set([remarkPreserveEmptyLinePlugin, syncHeadingIdPlugin].flat());

let locked = false;
/** The paragraphs, lists and other blocks of the markdown that was opened. */
let opened = new Set<string>();
let onChange: ((content: string) => void) | undefined;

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
    ctx.update(remarkStringifyOptionsCtx, (options) => ({ ...options, rule: "-" as const }));
    ctx.set(editorViewOptionsCtx, {
      attributes: { class: "note-text", "aria-label": "Note", "aria-multiline": "true", spellcheck: "false" },
      dispatchTransaction(this: EditorView, tr) {
        // What is typed while the editor closes would be lost.
        if (locked && tr.docChanged) return;

        this.updateState(this.state.apply(tr));
        if (tr.docChanged) onChange?.(readText());
      },
    });
  })
  .use(commonmark.filter((plugin) => !unused.has(plugin)))
  .use([emptyParagraph, gfm, taskCheckboxPlugin, typedLink, typedAddresses, clipboard, history, trailing].flat())
  .create();

const view = editor.ctx.get(editorViewCtx);

/** The markdown of the text. An address still being typed is a link already. */
function readText() {
  const doc = linkAddresses(view.state, { all: true })?.doc ?? view.state.doc;
  return dropEscapes(editor.ctx.get(documentSerializerCtx)(doc, markdownSourceKey.getState(view.state)));
}

const parse = (markdown: string) => editor.ctx.get(remarkCtx).parse(markdown);

/** What the markdown says, to compare two ways to write it. */
const meaning = (markdown: string) => JSON.stringify(parse(markdown), (key, value) => (key === "position" ? undefined : value));

/** Where the blocks of the markdown start and end. */
const blocksOf = (markdown: string) => parse(markdown).children.map(({ position }) => [position!.start.offset!, position!.end.offset!] as const);

const escape = /\\([!-/:-@[-`{-~])/g;

/**
 * Takes out the backslashes that change nothing. The writer puts one before every character that could mean something in
 * markdown, and agents would read them all. Only the blocks that were edited are cleaned: the others stay as they were.
 */
function dropEscapes(markdown: string): string {
  if (markdown.search(escape) === -1) return markdown;

  let clean = "";
  let done = 0;
  for (const [start, end] of blocksOf(markdown)) {
    const block = markdown.slice(start, end);
    clean += markdown.slice(done, start) + (opened.has(block) ? block : dropFromBlock(block));
    done = end;
  }
  clean += markdown.slice(done);

  // A block can read differently among the others, as [^1] does next to a footnote.
  return meaning(clean) === meaning(markdown) ? clean : markdown;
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
  const { doc } = editor.ctx.get(sourceParserCtx)(content);
  opened = new Set(blocksOf(content).map(([start, end]) => content.slice(start, end)));
  view.updateState(EditorState.create({ doc, plugins: view.state.plugins }));
  parent.append(view.dom);
  locked = false;
  onChange = change;

  return () => {
    onChange = undefined;
    view.dom.remove();
  };
}

/** Puts the caret where it was in the text that was read, or at the end, and gives the text the focus. */
export function placeCaret(caret?: Caret) {
  const point = caret && pointOf(view.dom, caret);
  const { doc, tr } = view.state;
  view.dispatch(tr.setSelection(point ? Selection.near(doc.resolve(view.posAtDOM(point.node, point.offset))) : Selection.atEnd(doc)));
  view.focus();
  if (caret) scrollToPlace(view.dom, caret);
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
