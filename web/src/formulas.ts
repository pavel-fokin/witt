/** Formulas are drawn when a note is read, and stand as they are written when it is edited. */
import rehypeKatex from "rehype-katex";
import type { Element } from "./tasks";

/** A formula as the editor shows it. `source` starts with the dollars before it, or with the fence of a code block, which the editor does not show. */
export function writtenFormula(source: string, value: string): string {
  const dollars = /^\$*/.exec(source)![0];
  // The editor knows no formulas, so a backslash before a sign only escapes it.
  return dollars ? (dollars + value + dollars).replace(/\\([!-/:-@[-`{-~])/g, "$1") : value;
}

const hasClass = ({ properties }: Element, ...names: string[]) => names.some((name) => (properties?.className as string[] | undefined)?.includes(name));

const textOf = ({ value, children }: Element): string => value ?? children?.map(textOf).join("") ?? "";

/** A rehype plugin that draws the formulas. Each has in `data-written` how it is written, for the places in the text. */
export function rehypeFormulas() {
  const draw = rehypeKatex() as unknown as (tree: Element, file: object) => void;

  return (tree: Element, file: { toString(): string }) => {
    const text = file.toString();
    const written: string[] = [];
    const read = (node: Element, start = 0) => {
      const from = node.position?.start.offset ?? start;
      if (hasClass(node, "language-math")) written.push(writtenFormula(text.slice(from), textOf(node)));
      else node.children?.forEach((child) => read(child, from));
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
