/** What this file needs of a node of the markdown tree. */
type Node = {
  type: string;
  children?: Node[];
  ordered?: boolean | null;
  position?: { start: { offset?: number }; end: { offset?: number } };
  data?: { hName?: string; hProperties?: Record<string, string> };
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

  for (const [keptBefore, keptAfter] of [...common(sources(old), sources(now)), [before.length, after.length]]) {
    const gone = before.slice(i, keptBefore);
    const come = after.slice(j, keptAfter);

    if (gone.length === 1 && come.length === 1 && isSameList(gone[0], come[0])) {
      compare({ ...old, node: gone[0] }, { ...now, node: come[0] });
      result.push(come[0]);
    } else {
      // The address of a link by reference is not seen, and the old one would win over the new.
      result.push(...gone.filter(({ type }) => type !== "definition" && type !== "footnoteDefinition").map((node) => mark(node, "removed")));
      result.push(...come.map((node) => mark(node, "added")));
    }

    if (keptAfter < after.length) result.push(after[keptAfter]);
    i = keptBefore + 1;
    j = keptAfter + 1;
  }

  now.node.children = result;
}

const isSameList = (a: Node, b: Node) => a.type === "list" && b.type === "list" && a.ordered === b.ordered;

/** The text of every child. A new number does not make another item. */
const sources = ({ node, text }: Side) =>
  (node.children ?? []).map(({ type, position }) => {
    const source = text.slice(position?.start.offset, position?.end.offset).trim();
    return type === "listItem" ? source.replace(/^\d+[.)]/, "") : source;
  });

/** The places of the longest run of texts that both lists have in the same order. */
function common(a: string[], b: string[]): [number, number][] {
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

/** A list takes only items, so an item is marked itself. Any other block goes into an element that says what happened to it. */
function mark(node: Node, change: Change): Node {
  const hProperties = { dataChange: change };
  if (node.type === "listItem") return { ...node, data: { ...node.data, hProperties } };

  return { type: "change", children: [node], data: { hName: change === "added" ? "ins" : "del", hProperties } };
}
