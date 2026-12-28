/**
 * How the lines of a note are seen. In a paragraph of the text itself each line of the markdown is a line, and so is every
 * blank line between blocks. In lists, quotes and tables a line break is a space, as markdown has it.
 */
import type { Element } from "./tasks";

type Node = { type: string; value?: string; children?: Node[] };

/** Where the blank lines between two blocks end, without the one that parts them anyway. None if there is more than space between them. */
export function moreBlankLines(text: string, from: number, to: number): number[] {
  const gap = text.slice(from, to);
  if (gap.trim()) return [];

  return [...gap.matchAll(/\r\n?|\n/g)].slice(1, -1).map(({ 0: ending, index }) => from + index + ending.length);
}

/** Also those inside marks and links. */
const breakLines = (nodes: Node[]): Node[] =>
  nodes.flatMap((node) => {
    if (node.children) return { ...node, children: breakLines(node.children) };
    if (node.type !== "text" || !/[\r\n]/.test(node.value!)) return node;

    const lines = node.value!.split(/[\t ]*(?:\r\n?|\n)[\t ]*/);
    return lines.flatMap((value, index) => [...(index ? [{ type: "break" }] : []), ...(value ? [{ type: "text", value }] : [])]);
  });

/** A remark plugin that makes breaks of the line breaks, already as it parses, so all that reads the tree sees the lines. After the plugins that add syntax. */
export function remarkLines(this: { data(): object }) {
  const data = this.data() as { fromMarkdownExtensions?: object[] };
  const split = (tree: Node) => {
    for (const node of tree.children!) if (node.type === "paragraph") node.children = breakLines(node.children!);
  };
  (data.fromMarkdownExtensions ??= []).push({ transforms: [split] });
}

/** A rehype plugin that shows the blank lines between blocks that markdown leaves out, as the editor does. */
export function rehypeBlankLines() {
  return (tree: Element, file: { toString(): string }) => {
    const text = file.toString();
    let end: number | undefined;
    tree.children = tree.children!.flatMap((node) => {
      // What a view of changes puts around a block has no place of its own. The old text in it is not from this one.
      const placed = node.position ? node : node.children?.find(({ position }) => position);
      const isOld = [node, placed].some((element) => element?.properties?.dataChange === "removed" || element?.properties?.dataOld !== undefined);
      const place = isOld ? undefined : placed?.position;
      if (place?.start.offset === undefined) return node;

      const count = end === undefined ? 0 : moreBlankLines(text, end, place.start.offset).length;
      end = place.end?.offset;
      const blank = (): Element => ({ type: "element", tagName: "p", properties: { className: ["blank"] }, children: [{ type: "element", tagName: "br", properties: {}, children: [] }] });
      return [...Array.from({ length: count }, blank), node];
    });
  };
}
