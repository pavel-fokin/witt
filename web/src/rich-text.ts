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
  codeBlockSchema,
  commonmark,
  emphasisSchema,
  emphasisStarInputRule,
  emphasisUnderscoreInputRule,
  paragraphSchema,
  remarkPreserveEmptyLinePlugin,
  strongInputRule,
  strongSchema,
  syncHeadingIdPlugin,
} from "@milkdown/kit/preset/commonmark";
import { gfm, remarkGFMPlugin, strikethroughInputRule, strikethroughSchema, taskCheckboxPlugin } from "@milkdown/kit/preset/gfm";
import { markRule } from "@milkdown/kit/prose";
import { InputRule } from "@milkdown/kit/prose/inputrules";
import type { Mark, Node } from "@milkdown/kit/prose/model";
import { Plugin, Selection, type EditorState, type Transaction } from "@milkdown/kit/prose/state";
import type { EditorView } from "@milkdown/kit/prose/view";
import { $inputRule, $prose, $remark, replaceAll } from "@milkdown/kit/utils";
import { caretOf, pointOf, scrollToPlace, type Caret } from "./caret";

/**
 * Finds text between two marks, as it is typed. The rules of Milkdown also take marks that stand apart from the text, as
 * in 2 * 3 * 4 or from ~5 to ~10, are not made for letters that are not Latin, and work in code that has no last ` yet.
 */
const between = (mark: string, end = "") =>
  new RegExp(`${outsideCode}${outsideAddress}(?<![\\p{L}\\p{N}:/])(${mark})(?!\\s)((?:(?!\\1).)+)(?<!\\s)${end}\\1$`, "u");
const outsideCode = "(?<=^(?:[^`]*`[^`]*`)*[^`]*)";
const outsideAddress = "(?<!https?://\\S*)";

const marker = ([text]: RegExpMatchArray) => ({ marker: text[0] });
const typedMarks = [
  $inputRule((ctx) => markRule(between("(?<!\\*)\\*\\*|(?<!_)__"), strongSchema.type(ctx), { getAttr: marker })),
  $inputRule((ctx) => markRule(between("(?<!\\*)\\*|(?<!_)_", outsideAddress), emphasisSchema.type(ctx), { getAttr: marker })),
  $inputRule((ctx) => markRule(between("(?<!~)~~?", outsideAddress), strikethroughSchema.type(ctx))),
];

/**
 * Markdown does not end _ before a letter, as in _id and user_name. What comes next is not known when the second _ is
 * typed, so a letter right after it brings both back.
 */
const typedLetter = $inputRule(
  () =>
    new InputRule(/[\p{L}\p{N}]$/u, (state, [letter], start) => {
      const $start = state.doc.resolve(start);
      const mark = $start.nodeBefore?.marks.find(({ attrs }) => attrs.marker === "_");
      if (!mark || $start.textOffset > 0 || !state.storedMarks || mark.isInSet(state.storedMarks)) return null;

      let from = start;
      for (let i = $start.index(); i > 0 && mark.isInSet($start.parent.child(i - 1).marks); i--) from -= $start.parent.child(i - 1).nodeSize;

      const edge = mark.type.name === "strong" ? "__" : "_";
      return state.tr
        .removeMark(from, start, mark)
        .insertText(edge + letter, start)
        .insertText(edge, from);
    }),
);

const count = (text: string, char: string) => text.split(char).length - 1;

/** Whether code has been started before a place in a block: its first ` is there, and the last is not typed yet. */
const inOpenCode = (block: Node, offset: number) => count(block.textBetween(0, offset, undefined, " "), "`") % 2 === 1;

/** `[text](address)` becomes a link when its last bracket is typed, as `**text**` becomes bold. */
const typedLink = $inputRule(
  () =>
    new InputRule(/(?<!!)\[([^[\]]+)\]\((\S+)\)$/, (state, [, text, href], start, end) => {
      const { inlineCode, link } = state.schema.marks;
      const $start = state.doc.resolve(start);
      const from = start + 1;
      const to = from + text.length;
      // The address can have brackets of its own.
      if (count(href, "(") !== count(href, ")") || inOpenCode($start.parent, $start.parentOffset)) return null;
      // The text can be code, but not the brackets.
      if (state.doc.rangeHasMark(start, from, inlineCode) || state.doc.rangeHasMark(to, end, inlineCode)) return null;

      return state.tr.delete(to, end).addMark(from, to, link.create({ href })).delete(start, from);
    }),
);

/** The address that a word starts with, as markdown reads it: without the full stop after it, for one. */
function addressIn(word: string): string | undefined {
  const [link] = allOf(parse(word), "link");
  const address = link?.children?.[0]?.value;
  if (address && word.startsWith(address)) return address;
}

/** The links of the addresses that were typed. One that is being typed is left for later, unless `all` are asked for. */
function linkAddresses(state: EditorState, { all = false, before }: { all?: boolean; before?: EditorState }): Transaction | null {
  const { link, inlineCode } = state.schema.marks;
  const { tr, selection } = state;

  state.doc.descendants((block, start, parent) => {
    if (parent === state.doc && openedNodes.has(block)) return false;
    if (!block.isTextblock) return;
    if (block.type.spec.code) return false;

    // A node that is not text takes one place, as the character that stands for it here.
    const text = block.textBetween(0, block.content.size, undefined, "\ufffc");
    for (const { 0: word, index } of text.matchAll(/(?<![a-z])https?:\/\/[^\s\ufffc]+/gi)) {
      const from = start + 1 + index;
      const end = from + word.length;
      if (state.doc.rangeHasMark(from, end, inlineCode)) continue;

      const touched = selection.from <= end && selection.to >= from;
      const mark = link.isInSet(state.doc.nodeAt(from)!.marks);
      // A link that led where it said still does after its text is edited. Any other link is what the person made it.
      if (mark ? !before || !touched || !hasAddress(before.selection.$from.parent, mark) : !all && (touched || inOpenCode(block, index))) continue;

      const href = addressIn(word);
      if (!href || (mark && keepsAddress(block, index, mark, href)) || hasOtherLink(state.doc, from, end, mark)) continue;

      if (mark) tr.removeMark(from, end, mark);
      tr.addMark(from, from + href.length, link.create({ ...mark?.attrs, href }));
    }
  });

  return tr.docChanged ? tr : null;
}

/** Whether a block has a link with its own address as the text. */
const hasAddress = (block: Node, link: Mark) => block.children.some((node) => node.text === link.attrs.href && link.isInSet(node.marks));

/** Whether the link at a place of a block still says its address, and nothing was typed on to it. */
function keepsAddress(block: Node, offset: number, link: Mark, address: string) {
  const text = block.childAfter(offset).node?.text;
  return text === link.attrs.href && address.length <= text!.length;
}

function hasOtherLink(doc: Node, from: number, to: number, link?: Mark) {
  let found = false;
  doc.nodesBetween(from, to, (node) => {
    found ||= node.marks.some((mark) => mark.type.name === "link" && !(link && mark.eq(link)));
  });
  return found;
}

const typedAddresses = $prose(
  () =>
    new Plugin({
      appendTransaction: (steps, before, state) => linkAddresses(state, { before: steps.some((step) => step.docChanged) ? before : undefined }),
    }),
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

/** Keeps what stands after the language of a code block, such as a title. */
const codeBlock = codeBlockSchema.extendSchema((prev) => (ctx) => {
  const schema = prev(ctx);

  return {
    ...schema,
    attrs: { ...schema.attrs, meta: { default: null, validate: "string|null" } },
    parseMarkdown: {
      ...schema.parseMarkdown,
      runner: (state, node, type) => {
        state.openNode(type, { language: node.lang ?? "", meta: node.meta ?? null });
        if (node.value) state.addText(node.value as string);
        state.closeNode();
      },
    },
    toMarkdown: {
      ...schema.toMarkdown,
      runner: (state, node) => void state.addNode("code", undefined, node.textContent, { lang: node.attrs.language, meta: node.attrs.meta }),
    },
  };
});

type Place = { offset?: number };
type MarkdownNode = {
  type: string;
  value?: string;
  identifier?: string;
  position?: { start: Place; end: Place };
  children?: MarkdownNode[];
};

/** Every node of a parsed markdown that has the type. */
const allOf = (node: MarkdownNode, type: string): MarkdownNode[] => [
  ...(node.type === type ? [node] : []),
  ...(node.children ?? []).flatMap((child) => allOf(child, type)),
];

/** Fills the short rows of a table at the end, as they are read. Otherwise the editor fills them at the start, and the cells move. */
const evenTables = $remark("evenTables", () => () => (tree) => {
  for (const { children: rows = [] } of allOf(tree, "table")) {
    const width = Math.max(...rows.map((row) => row.children!.length));
    for (const { children: cells } of rows) while (cells!.length < width) cells!.push({ type: "tableCell", children: [] });
  }
});

// An empty paragraph would be saved as <br />, and the id of a heading is of no use here.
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
/** The paragraphs, lists and other blocks of the markdown that was opened, as text and in the editor. */
let opened = new Set<string>();
let openedNodes = new Set<Node>();
/** Its link definitions, such as `[1]: address`, by name. The editor does not show them. */
let definitions = new Map<string, string>();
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
  .use([...commonmark, ...gfm].filter((plugin) => !unused.has(plugin)))
  .use([emptyParagraph, codeBlock, evenTables].flat())
  .use([...typedMarks, typedLetter, typedLink, typedAddresses])
  .use([taskCheckboxPlugin, clipboard, history, trailing].flat())
  .create();

const view = editor.ctx.get(editorViewCtx);

/** The markdown of the text. An address still being typed is a link already. */
function readText() {
  const doc = linkAddresses(view.state, { all: true })?.doc ?? view.state.doc;
  return dropEscapes(keepDefinitions(editor.ctx.get(documentSerializerCtx)(doc, markdownSourceKey.getState(view.state))));
}

const definitionsOf = (markdown: string) =>
  new Map(
    allOf(parse(markdown), "definition").map(({ identifier, position }) => [identifier!, markdown.slice(position!.start.offset, position!.end.offset)]),
  );

/** Puts back the link definitions that the writer left out: it keeps only those that a block it did not write needs. */
function keepDefinitions(markdown: string): string {
  if (definitions.size === 0 || markdown.trim() === "") return markdown;

  const written = definitionsOf(markdown);
  const lost = [...definitions].filter(([name]) => !written.has(name)).map(([, text]) => text);
  return lost.length === 0 ? markdown : `${markdown.trimEnd()}\n\n${lost.join("\n")}\n`;
}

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
  openedNodes = new Set(view.state.doc.children);
  definitions = definitionsOf(content);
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
  // What the editor adds to the text by itself, as a line after a list, is not for the person to undo.
  tr.setMeta("addToHistory", false);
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
