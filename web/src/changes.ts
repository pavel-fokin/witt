/** What this file needs of a node of the markdown tree. */
export type Node = {
  type: string;
  children?: Node[];
  ordered?: boolean | null;
  start?: number | null;
  checked?: boolean | null;
  position?: { start: { offset?: number; column: number }; end: { offset?: number } };
  data?: { hName?: string; hProperties?: Record<string, string | number> };
};

type Change = "added" | "removed";

/**
 * A remark plugin that marks what the text has and `previous` did not, and puts back what it no longer has, marked as
 * removed. The unit is a block, such as a paragraph or a table, in a list an item, and in a paragraph with some lines that
 * stayed, a line.
 */
export function remarkChanges(this: { parse(text: string): unknown }, previous: string) {
  return (tree: Node, file: { toString(): string }) => {
    compare({ node: this.parse(previous) as Node, text: previous }, { node: tree, text: file.toString() });
  };
}

type Side = { node: Node; text: string };

/** Marks the children of the new node, and adds those that only the old one has. */
function compare(old: Side, now: Side) {
  const before = old.node.children ?? [];
  const after = now.node.children ?? [];
  const result: Node[] = [];
  let i = 0;
  let j = 0;

  // Marks everything up to a pair of places, and goes past it.
  const replace = (toBefore: number, toAfter: number) => {
    // A definition is not seen where it stands, and the old one would win over the new.
    result.push(...before.slice(i, toBefore).filter((node) => !isDefinition(node)).map((node) => mark(node, "removed")));
    result.push(...after.slice(j, toAfter).map((node) => mark(node, "added")));
    i = toBefore + 1;
    j = toAfter + 1;
  };

  // The items put back as removed would shift the numbers after them.
  if (now.node.ordered) after.forEach((item, index) => (item.data = { hProperties: { value: (now.node.start ?? 1) + index } }));

  for (const [keptBefore, keptAfter] of [...common(sources(before, old.text), sources(after, now.text)), [before.length, after.length]]) {
    // Between two blocks that stayed, a list in both is the same list with other items, and a paragraph the same with other lines.
    for (let next = j; next < keptAfter; next++) {
      const same = before.findIndex((node, index) => index >= i && index < keptBefore && (isSameList(node, after[next]) || shareLine(node, after[next])));
      if (same === -1) continue;

      replace(same, next);
      if (after[next].type === "paragraph") compareLines(before[same], after[next]);
      else compare({ ...old, node: before[same] }, { ...now, node: after[next] });
      result.push(after[next]);
    }

    replace(keptBefore, keptAfter);
    if (keptAfter < after.length) result.push(after[keptAfter]);
  }

  now.node.children = result;
}

/** The lines of a paragraph. One that is not a block of the text itself has no breaks but those written as such. */
function linesOf({ children }: Node): Node[] {
  const lines: Node[] = [{ type: "line", children: [] }];
  for (const node of children!) {
    if (node.type === "break") lines.push({ type: "line", children: [] });
    else lines.at(-1)!.children!.push(node);
  }
  return lines;
}

/** Kept, as each paragraph is compared with many. */
const looks = new WeakMap<Node, Set<string>>();

function looksOf(paragraph: Node): Set<string> {
  const known = looks.get(paragraph) ?? new Set(linesOf(paragraph).map(look));
  looks.set(paragraph, known);
  return known;
}

const shareLine = (a: Node, b: Node) => a.type === "paragraph" && b.type === "paragraph" && [...looksOf(a)].some((line) => looksOf(b).has(line));

/** Marks the lines that only the new paragraph has, and adds those that only the old one has. */
function compareLines(old: Node, now: Node) {
  const before = linesOf(old);
  const after = linesOf(now);
  const result: Node[] = [];
  let i = 0;
  let j = 0;
  for (const [a, b] of [...common(before.map(look), after.map(look)), [before.length, after.length]]) {
    result.push(...before.slice(i, a).map((line) => changed(line.children!, "removed")), ...after.slice(j, b).map((line) => changed(line.children!, "added")));
    if (b < after.length) {
      // What is marked stands on a line of its own anyway.
      if (result.length && result.at(-1)!.type !== "change") result.push({ type: "break" });
      result.push(...after[b].children!);
    }
    i = a + 1;
    j = b + 1;
  }
  now.children = result;
}

/**
 * The tree as it is seen. How the markdown was written does not count: the numbers, bullets and indents of a list, the
 * marks around emphasis, and a line break that is seen as a space. The editor writes all of these its own way.
 */
export function look(node: Node): string {
  return JSON.stringify(node, function (this: Node, key, value) {
    if (key === "position" || key === "data" || key === "spread" || key === "start" || key === "referenceType") return undefined;
    if (key === "value" && this.type === "text") return value.replace(/\s+/g, " ");
    // In one order, however the node was made.
    return value?.constructor === Object ? Object.fromEntries(Object.entries(value).sort()) : value;
  });
}

export const isDefinition = ({ type }: Node) => type === "definition" || type === "footnoteDefinition";

const isSameList = (a: Node, b: Node) => a.type === "list" && b.type === "list" && a.ordered === b.ordered;

/** The text of every child. A new number does not make another item. */
const sources = (children: Node[], text: string) =>
  children.map(({ type, position }) => {
    const source = text.slice(position?.start.offset, position?.end.offset).trim();
    return type === "listItem" ? source.replace(/^\d+[.)]/, "") : source;
  });

/** The places of the longest run of texts that both lists have in the same order. */
export function common(a: string[], b: string[]): [number, number][] {
  // The length of that run from each pair of places to the ends.
  const length = Array.from({ length: a.length + 1 }, () => new Uint32Array(b.length + 1));
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      length[i][j] = a[i] === b[j] ? length[i + 1][j + 1] + 1 : Math.max(length[i + 1][j], length[i][j + 1]);
    }
  }

  const pairs: [number, number][] = [];
  for (let i = 0, j = 0; i < a.length && j < b.length; ) {
    if (a[i] === b[j]) pairs.push([i++, j++]);
    else if (length[i + 1][j] >= length[i][j + 1]) i++;
    else j++;
  }

  return pairs;
}

/**
 * A list takes only items, so an item is marked itself. The text of a footnote is seen at the end of the note, so it is
 * marked there. Any other block goes into an element that says what happened to it.
 */
function mark(node: Node, change: Change): Node {
  if (node.type === "listItem") return { ...node, data: { hProperties: { ...node.data?.hProperties, dataChange: change } } };
  if (isDefinition(node)) return { ...node, children: node.children?.map((child) => mark(child, change)) };

  return changed([node], change);
}

const changed = (children: Node[], change: Change): Node => ({
  type: "change",
  children,
  data: { hName: change === "added" ? "ins" : "del", hProperties: { dataChange: change } },
});
