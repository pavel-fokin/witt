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
 * removed. The unit is a block, such as a paragraph or a table, and in a list an item.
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
    // Between two blocks that stayed, a list in both is the same list with other items.
    for (let next = j; next < keptAfter; next++) {
      const same = before.findIndex((node, index) => index >= i && index < keptBefore && isSameList(node, after[next]));
      if (same === -1) continue;

      replace(same, next);
      compare({ ...old, node: before[same] }, { ...now, node: after[next] });
      result.push(after[next]);
    }

    replace(keptBefore, keptAfter);
    if (keptAfter < after.length) result.push(after[keptAfter]);
  }

  now.node.children = result;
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

  return { type: "change", children: [node], data: { hName: change === "added" ? "ins" : "del", hProperties: { dataChange: change } } };
}
