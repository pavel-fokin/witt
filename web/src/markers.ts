import type { RevisionSummary } from "./api";
import { common, isDefinition, type Node } from "./changes";

/** A revision that leaves marks. Level 0 is the strongest. One that is `unread` was found by this very reading. */
export type Marked = RevisionSummary & { level: 0 | 1 | 2; unread: boolean };

/** What one place of the text shows. `old` is how the place was before the revision, "" for text that was added. */
export type Mark = Marked & { kind: "changed" | "added" | "removed"; old: string };

/**
 * The versions of a note that its marks come from, the oldest first, up to the one the person reads. A step with `by` is
 * the work of that agent revision, any other is where the marks start or the person's own edit.
 */
export type ChangeHistory = { key: string; steps: { text: string; by?: Marked }[] };

/** A removal, before the unit at `at`, or after the last one when `at` is the number of units. `sources` are what was there. */
type Gap = { at: number; mark: Mark; sources: string[] };

/** The places that a mark can have, as they are seen: top-level blocks, in a list its items, and at the end the footnotes. */
function unitsOf(root: Node, text: string) {
  const children = root.children ?? [];
  const blocks = children.filter((node) => !isDefinition(node)).flatMap((node) => (node.type === "list" ? itemsOf(node, text) : [{ node, source: sourceOf(node, text) }]));
  const notes = children.filter(({ type }) => type === "footnoteDefinition").flatMap((note) => (note.children ?? []).map((node) => ({ node, source: sourceOf(node, text) })));
  const units = [...blocks, ...notes];

  return {
    /** How many are not footnotes. */
    body: blocks.length,
    nodes: units.map(({ node }) => node),
    sources: units.map(({ source }) => source),
    raw: units.map(({ node: { position } }) => text.slice(position?.start.offset, position?.end.offset)),
  };
}

const itemsOf = ({ children = [], ordered }: Node, text: string) =>
  children.map((node) => ({ node, source: `${ordered ? "1." : "-"} ${node.checked ?? ""}(${(node.children ?? []).map((child) => sourceOf(child, text)).join("\n")})` }));

/** What is compared. The numbers, bullets and indents of a list are not a change: the editor writes a whole list its own way. */
function sourceOf(node: Node, text: string): string {
  if (node.type === "list") return itemsOf(node, text).map(({ source }) => source).join("\n");

  const { start, end } = node.position!;
  return text.slice(start.offset, end.offset).replace(new RegExp(`\\n {0,${start.column - 1}}`, "g"), "\n").trim();
}

/** A version, with a mark or none for each of its units. */
type Version = { units: ReturnType<typeof unitsOf>; marks: (Mark | undefined)[]; gaps: Gap[] };

/** Carries the marks of a version to the next one, and adds those of `by`, if the step is the work of an agent. */
function walk({ units: before, marks, gaps }: Version, now: Version["units"], by?: Marked): Version {
  const next: (Mark | undefined)[] = now.nodes.map(() => undefined);
  const removed: Gap[] = [];
  const kept: Gap[] = [];
  let i = 0;
  let j = 0;

  for (const [a, b] of [...common(before.sources, now.sources), [before.nodes.length, now.nodes.length]]) {
    if (by) {
      const old = before.raw.slice(i, a);
      const kind = old.length ? "changed" : "added";
      // As many as before: each has its own old text. Otherwise the new ones are one place, with one mark.
      const all: Mark = { ...by, kind, old: old.join("\n\n") };
      for (let k = j; k < b; k++) next[k] = old.length === b - j ? { ...by, kind, old: old[k - j] } : all;
      if (b === j && a > i) removed.push({ at: b, mark: { ...all, kind: "removed" }, sources: before.sources.slice(i, a) });
    }

    // What was removed there can be back. If not, it stays before what was after it, also when that is changed.
    const added = now.sources.slice(j, b);
    kept.push(...gaps.filter(({ at, sources }) => at >= i && at <= a && !sources.every((source) => added.includes(source))).map((gap) => ({ ...gap, at: gap.at === i ? j : b })));

    if (a < before.nodes.length) next[b] = marks[a];
    i = a + 1;
    j = b + 1;
  }

  return { units: now, marks: next, gaps: [...kept, ...removed] };
}

/** Without a mark, the element goes on with the one before it. */
function addProp(node: Node, name: string, mark?: Mark) {
  // Raw HTML is shown as text, which has no element, and KaTeX puts its own element in place of a formula's.
  if (node.type === "html" || node.type === "math") Object.assign(node, { type: "change", children: [{ ...node }], data: { hName: "div" } });

  node.data = { ...node.data, hProperties: { ...node.data?.hProperties, [name]: mark ? JSON.stringify(mark) : "" } };
}

/**
 * A remark plugin that finds which places of the text were changed by agents, and not by the person after them. The mark
 * of a place is in `data-mark` of its first element, empty in the others, and that of removed text in
 * `data-removed-before` or `-after` of the element next to it.
 */
export function remarkMarks(this: { parse(text: string): unknown }, { steps }: ChangeHistory) {
  return (tree: Node, file: { toString(): string }) => {
    let version: Version = { units: { body: 0, nodes: [], sources: [], raw: [] }, marks: [], gaps: [] };
    steps.forEach(({ text, by }, index) => {
      // The last one is the text being rendered.
      const units = index === steps.length - 1 ? unitsOf(tree, file.toString()) : unitsOf(this.parse(text) as Node, text);
      version = walk(version, units, by);
    });

    const { units, marks, gaps } = version;
    units.nodes.forEach((node, index) => {
      // A footnote goes on with nothing: they are in the order of their numbers, and only those that the text has.
      const goesOn = index < units.body && marks[index] === marks[index - 1];
      if (marks[index]) addProp(node, "dataMark", goesOn ? undefined : marks[index]);
    });

    // One removal marker for a place, that of the latest revision.
    const latest = new Map<number, Mark>();
    for (const { at, mark } of gaps) if (mark.number > (latest.get(at)?.number ?? 0)) latest.set(at, mark);
    for (const [at, mark] of latest) {
      if (at < units.nodes.length) addProp(units.nodes[at], "dataRemovedBefore", mark);
      else if (at > 0) addProp(units.nodes[at - 1], "dataRemovedAfter", mark);
    }
  };
}
