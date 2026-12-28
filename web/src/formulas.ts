/** Formulas are drawn when a note is read, and stand as they are written when it is edited. */
import rehypeKatex from "rehype-katex";
import type { Element } from "./tasks";

/** What is needed here of a node of the markdown. */
export interface Markdown {
  type: string;
  value?: string;
  children?: Markdown[];
  position?: { start: { line: number; offset?: number }; end: { line: number; offset?: number } };
}

type Parse = (markdown: string) => Markdown;

const linesOf = (text: string) => text.split(/\r\n?|\n/);

/** The dollars that close a block, or nothing if it goes on to the end of what it is in. Its value has then all its other lines. */
function closingOf(raw: string, value: string): string | undefined {
  const closing = /[\r\n][\t >]*(\$+)\s*$/.exec(raw)?.[1];
  const isLast = !value || linesOf(raw.trimEnd()).length === linesOf(value).length + 2;
  return closing && isLast && closing.length >= /^\$*/.exec(raw)![0].length ? closing : undefined;
}

/** A formula as the editor shows it: as it is written. `raw` is its part of the source, with the marks of the lists and quotes it is in. A code block is shown without its fences. */
export function writtenFormula(raw: string, value: string, isBlock: boolean): string {
  const dollars = /^\$*/.exec(raw)![0];
  if (!dollars) return value;

  if (isBlock) {
    const lines = linesOf(raw);
    const closing = closingOf(raw, value);
    const hasValue = lines.length > (closing ? 2 : 1);
    return [lines[0], ...(hasValue ? [value] : []), ...(closing ? [closing] : [])].join("\n");
  }

  // A space or a new line at both ends is not a part of the value.
  const inner = raw.slice(dollars.length, -dollars.length);
  const start = /^\s/.exec(inner)?.[0];
  const end = /[\r\n][\t >]*$/.test(inner) ? "\n" : / $/.exec(inner)?.[0];
  return start && end && value.trim() ? dollars + start + value + end + dollars : dollars + value + dollars;
}

/** Parses markdown. Two dollars that open a block and nothing that closes it are a text here, or the rest of a note would be a formula. */
export function parseFormulas(source: string, parse: Parse, tree = parse(source)): Markdown {
  const open: { from: number; to: number; size: number }[] = [];
  const findOpen = ({ type, position, value, children }: Markdown) => {
    const [from, to] = [position?.start.offset, position?.end.offset];
    const raw = source.slice(from, to);
    if (type === "math" && !closingOf(raw, value!)) open.push({ from: from!, to: to!, size: /^\$*/.exec(raw)![0].length });
    children?.forEach(findOpen);
  };
  findOpen(tree);
  if (open.length === 0) return tree;

  // Until it is parsed, a character that no text uses stands for these dollars.
  let code = 0xe000;
  while (source.includes(String.fromCharCode(code))) code++;
  const sign = String.fromCharCode(code);
  const hidden = source.replace(/^([^$\r\n]*)(\$+)(?=[^$\r\n]*$)/gm, (line, before: string, dollars: string, start: number) => {
    const at = start + before.length;
    // What does not close a block closes none of those that would start inside it, so all are taken at once.
    return open.some(({ from, to, size }) => from <= at && at < to && size <= dollars.length) ? before + sign.repeat(dollars.length) : line;
  });
  const restore = (node: object) => {
    for (const [key, value] of Object.entries(node)) {
      if (typeof value === "string") Object.assign(node, { [key]: value.replaceAll(sign, "$") });
      else if (value && typeof value === "object") restore(value);
    }
  };
  const parsed = parseFormulas(hidden, parse);
  restore(parsed);
  return parsed;
}

/** A remark plugin that makes text of the formulas, as they are written. One in a block stays a line among those next to it. */
export const formulasAsText = (parse: Parse) => (tree: Markdown, file: { toString(): string }) => {
  const source = file.toString();
  const visit = (node: Markdown) => {
    const children: Markdown[] = [];
    for (const child of node.children!) {
      const { type, position, value } = child;
      const isBlock = type === "math";
      const above = children.at(-1);
      let shown = child;
      if (isBlock || type === "inlineMath") {
        const text = { type: "text", value: writtenFormula(source.slice(position!.start.offset, position!.end.offset), value!, isBlock), position };
        shown = isBlock ? { type: "paragraph", children: [text], position } : text;
      } else if (child.children) visit(child);

      // Only a formula can follow a paragraph, or be followed by one, without a blank line.
      if (above?.type === "paragraph" && shown.type === "paragraph" && above.position!.end.line + 1 === position!.start.line) {
        above.children!.push({ type: "text", value: "\n" }, ...shown.children!);
        above.position = { start: above.position!.start, end: position!.end };
      } else children.push(shown);
    }
    node.children = children;
  };
  tree.children = parseFormulas(source, parse, tree).children;
  visit(tree);
};

/** The same text with only its spaces, new lines and dollars, so that nothing but a formula can be found in it. */
const hide = (text: string) => text.replace(/[^\s$]/g, "a");

type Found = { from: number; to: number; isBlock: boolean };

/** Where the formulas are in a text of which the rest is hidden. */
function formulasIn(hidden: string, parse: Parse): Found[] {
  if (!hidden.includes("$")) return [];

  const found: Found[] = [];
  const visit = ({ type, position, children }: Markdown) => {
    if (type === "math" || type === "inlineMath") found.push({ from: position!.start.offset!, to: position!.end.offset!, isBlock: type === "math" });
    children?.forEach(visit);
  };
  // A line that starts with many spaces is no code: they are saved in another way.
  visit(parseFormulas(hidden.replace(/^(?= {4}| {0,3}\t)[ \t]+/gm, (spaces) => "a".repeat(spaces.length)), parse));
  return found;
}

/** Where the blocks of formulas are in the text of a paragraph. */
export const formulaBlocksIn = (text: string, parse: Parse) => formulasIn(hide(text), parse).filter(({ isBlock }) => isBlock);

/** The text of a node, or one character for a node that is not text. One that has a dollar gets its own. */
function textIn({ type, value = "", ...node }: Markdown): string {
  if (type === "text") return value;
  if (type === "break") return "\n";
  if (type === "inlineCode") return `\`${value}\``;
  return JSON.stringify(node).includes("$") ? "\ufffd" : "\ufffc";
}

/** Dollars in code are no formula. */
const hiddenIn = (node: Markdown) => (node.type === "inlineCode" ? `\`${hide(node.value!)}\`` : hide(textIn(node)));

/** The writer of a text of markdown that puts no backslashes into its formulas. The rest is as `write` does it. */
export function keepFormulas(
  // Its types are those of a package that is not one of ours.
  write: (node: any, parent: any, state: any, info: any) => string,
  parse: Parse,
) {
  /** Where the formulas are among the children of a node, and where each child starts. */
  const known = new WeakMap<Markdown[], { formulas: Found[]; starts: Map<Markdown, number> }>();

  const find = (children: Markdown[], canBeBlock: boolean) => {
    const starts = new Map<Markdown, number>();
    let size = 0;
    for (const child of children) {
      starts.set(child, size);
      size += textIn(child).length;
    }
    // After a letter no block can start.
    const before = canBeBlock ? "" : "a";
    const text = before + children.map(textIn).join("");
    const isWritten = ({ from, to, isBlock }: Found) => {
      const formula = text.slice(from, to);
      // It may end in the middle of a link.
      if (formula.includes("\ufffd")) return false;
      if (isBlock || !formula.includes("\n")) return true;
      // Among the lines of one that is typed can be a list.
      const [line, ...more] = parse(`a${formula}`).children!;
      return more.length === 0 && line.children?.[1]?.type === "inlineMath";
    };
    const formulas = formulasIn(before + children.map(hiddenIn).join(""), parse).filter(isWritten).map(({ from, to, isBlock }) => ({
      // The spaces before a block are a part of it.
      from: (isBlock ? text.lastIndexOf("\n", from) + 1 : from) - before.length,
      to: to - before.length,
      isBlock,
    }));
    return { formulas, starts };
  };

  return (node: Markdown, parent: Markdown | undefined, state: { stack: string[] }, info: { before: string; after: string }): string => {
    const children = parent?.children ?? [node];
    if (!known.has(children)) known.set(children, find(children, parent?.type === "paragraph" && !state.stack.includes("tableCell")));
    const { formulas, starts } = known.get(children)!;
    const value = node.value ?? "";
    const start = starts.get(node)!;
    const here = formulas.filter(({ from, to }) => from < start + value.length && start < to);
    if (here.length === 0) return write(node, parent, state, info);

    let result = "";
    let done = 0;
    const writeTo = (end: number) => {
      if (end <= done) return;
      const isEnd = end === value.length;
      // With the dollar after it, or its spaces would be written as those at the end of a line.
      const piece = { ...node, value: value.slice(done, isEnd ? end : end + 1) };
      const isLast = isEnd && children.at(-1) === node;
      const written = write(piece, { ...parent, children: isLast ? [piece] : [] }, state, { ...info, before: result.at(-1) ?? info.before, after: isEnd ? info.after : "a" });
      result += isEnd ? written : written.slice(0, -1);
    };
    for (const formula of here) {
      const [from, to] = [formula.from, formula.to].map((place) => Math.min(Math.max(place - start, 0), value.length));
      writeTo(from);
      const written = value.slice(from, to);
      // In a table a | would start the next cell.
      result += state.stack.includes("tableCell") ? written.replace(/\\[\\|]|\|/g, (sign) => (sign === "|" ? "\\|" : sign)) : written;
      done = to;
    }
    writeTo(value.length);
    return result;
  };
}

const hasClass = ({ properties }: Element, ...names: string[]) => names.some((name) => (properties?.className as string[] | undefined)?.includes(name));

const textOf = ({ value, children }: Element): string => value ?? children?.map(textOf).join("") ?? "";

/** A rehype plugin that draws the formulas. Each has in `data-written` how it is written, for the places in the text. */
export function rehypeFormulas() {
  const draw = rehypeKatex() as unknown as (tree: Element, file: object) => void;

  return (tree: Element, file: { toString(): string }) => {
    const text = file.toString();
    const written: string[] = [];
    const read = (node: Element, around?: Element["position"]) => {
      const position = node.position ?? around;
      if (hasClass(node, "language-math")) written.push(writtenFormula(text.slice(position?.start.offset, position?.end?.offset), textOf(node), hasClass(node, "math-display")));
      else node.children?.forEach((child) => read(child, position));
    };
    const mark = (node: Element) => {
      if (hasClass(node, "katex", "katex-display", "katex-error")) node.properties!.dataWritten = written.shift();
      else node.children?.forEach(mark);
    };

    read(tree);
    draw(tree, file);
    mark(tree);
  };
}
