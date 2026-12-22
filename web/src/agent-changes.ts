/** What agents changed in a note since the person saw it: the places, each with how it was before. */
import type { RevisionSummary } from "./api";
import { common, isDefinition, type Node as Block } from "./changes";

/** A node of the markdown tree, with what a comparison by word needs too. */
export type Node = Omit<Block, "children"> & {
  children?: Node[];
  value?: string;
  url?: string;
  title?: string | null;
  alt?: string | null;
  depth?: number;
  identifier?: string;
  label?: string;
  spread?: boolean | null;
};

/**
 * What a place can be, as it is seen: a top-level block, in a list an item, and at the end a footnote's block. `source`
 * is what is compared.
 */
export type Unit = { node: Node; parent: Node; source: string };

/**
 * A place that agents changed: the units of the text from `at`, `length` of them, and what was there before. Without
 * units the text was removed there, and without `old` it was added. `by` is the latest revision that touched it, and
 * `id` stays the same while later revisions come.
 */
export type Place = { id: string; at: number; length: number; old: Unit[]; by: RevisionSummary };

/** A version of the note. With `by` it is the work of that agent revision, any other is where the count starts or the person's own edit. */
export type Step = { text: string; by?: RevisionSummary };

/**
 * A link or an image that has its address in a definition gets it where it stands. So a new address is a change of the
 * words that carry it, and an old block does not need its definitions, which would win over the new ones.
 */
export function resolveReferences(root: Node): Node {
  const definitions = new Map<string, Node>();
  const visit = (node: Node, run: (node: Node) => void) => {
    run(node);
    node.children?.forEach((child) => visit(child, run));
  };

  visit(root, (node) => {
    if (node.type === "definition" && !definitions.has(node.identifier!)) definitions.set(node.identifier!, node);
  });
  visit(root, (node) => {
    const definition = (node.type === "linkReference" || node.type === "imageReference") && definitions.get(node.identifier!);
    if (!definition) return;

    Object.assign(node, { type: node.type === "linkReference" ? "link" : "image", url: definition.url, title: definition.title });
    delete node.identifier;
    delete node.label;
  });

  return root;
}

/**
 * The tree as it is seen. How the markdown was written does not count: the numbers, bullets and indents of a list, the
 * marks around emphasis, and where the lines of a paragraph break. The editor writes all of these its own way.
 */
export function look(node: Node): string {
  return JSON.stringify(node, function (this: Node, key, value) {
    if (key === "position" || key === "data" || key === "spread" || key === "start" || key === "referenceType") return undefined;
    if (key === "value" && this.type === "text") return value.replace(/\s+/g, " ");
    // In one order, however the node was made.
    return value?.constructor === Object ? Object.fromEntries(Object.entries(value).sort()) : value;
  });
}

/** The blocks that are looked into. All others but text are whole. */
export const containers = ["listItem", "list", "blockquote"];

export const isText = ({ type }: Node) => type === "paragraph" || type === "heading";

/** Such as a list item without text: there is nothing to see of it, so it is no place. */
const isEmpty = (node: Node): boolean => (isText(node) || containers.includes(node.type)) && node.children!.every(isEmpty);

/** The units of a text, in the order in which they are seen. */
export function unitsOf(root: Node): Unit[] {
  const children = root.children ?? [];
  const blocks = children
    .filter((node) => !isDefinition(node))
    .flatMap((node) =>
      node.type === "list"
        ? node.children!.map((item) => ({ node: item, parent: node, source: `${!!node.ordered} ${look(item)}` }))
        : [{ node, parent: root, source: look(node) }],
    )
    .filter(({ node }) => !isEmpty(node));

  // A footnote that nothing refers to is not on screen.
  const referred = new Set<string>();
  const find = (node: Node) => (node.type === "footnoteReference" ? void referred.add(node.identifier!) : node.children?.forEach(find));
  find(root);
  const notes = children
    .filter(({ type, identifier }) => type === "footnoteDefinition" && referred.has(identifier!))
    .flatMap((note) => note.children!.map((node) => ({ node, parent: note, source: `^${note.identifier} ${look(node)}` })));

  return [...blocks, ...notes];
}

/** The units from `a0` to `a1` of one version are those from `b0` to `b1` of the next. */
type Hunk = { a0: number; a1: number; b0: number; b1: number };

/** Where two versions differ. As many as before: each unit is a place of its own, with its own old text. */
function hunksOf(before: Unit[], now: Unit[]): Hunk[] {
  const sources = (units: Unit[]) => units.map(({ source }) => source);
  const hunks: Hunk[] = [];
  let i = 0;
  let j = 0;

  for (const [a, b] of [...common(sources(before), sources(now)), [before.length, now.length]]) {
    if (a - i === b - j) for (let k = 0; k < a - i; k++) hunks.push({ a0: i + k, a1: i + k + 1, b0: j + k, b1: j + k + 1 });
    else hunks.push({ a0: i, a1: a, b0: j, b1: b });
    i = a + 1;
    j = b + 1;
  }

  return hunks;
}

/** Whether a change of the text is one with a place that was there before it. */
function touches({ at, length, old }: Place, { a0, a1, b0, b1 }: Hunk, added: Unit[], byAgent: boolean): boolean {
  if (length) return a0 < at + length && a1 > at;

  // Removed text stays where it was, also when what is next to it changes. It goes with the change if that brings it back.
  if (at < a0 || at > a1) return false;
  const back = old.every(({ source }) => added.some((unit) => unit.source === source));
  return (a0 < at && at < a1) || back || (byAgent && (a0 === a1 || b0 === b1));
}

/** What the places of one version are in the next one, which the agent revision `by` made, or else the person. */
function step(places: Place[], before: Unit[], now: Unit[], newId: () => string, by?: RevisionSummary): Place[] {
  const hunks = hunksOf(before, now);
  // The changes that share a place go together.
  const groups: (Hunk & { joined: Place[] })[] = [];
  for (const hunk of hunks) {
    const added = now.slice(hunk.b0, hunk.b1);
    const joined = places.filter((place) => touches(place, hunk, added, !!by));
    const last = groups.at(-1);
    if (last && joined.some((place) => last.joined.includes(place))) {
      Object.assign(last, { a1: hunk.a1, b1: hunk.b1 });
      last.joined.push(...joined.filter((place) => !last.joined.includes(place)));
    } else groups.push({ ...hunk, joined });
  }

  // Where a place that no change touches is now.
  const moved = (at: number) => hunks.reduce((sum, { a0, a1, b0, b1 }) => (a1 <= at ? sum + (b1 - b0) - (a1 - a0) : sum), at);
  const touched = new Set(groups.flatMap(({ joined }) => joined));
  // With where each was before: that orders those that come to the same spot.
  const next: (Place & { was: number })[] = places.filter((place) => !touched.has(place)).map((place) => ({ ...place, at: moved(place.at), was: place.at }));

  for (const { a0, a1, b0, b1, joined } of groups) {
    if (!by) {
      // A place that the person has edited since is not a change. Of added text, what they left alone still is.
      for (const place of joined.filter(({ old, length }) => length && !old.length)) {
        let run: (typeof next)[number] | undefined;
        for (let k = place.at; k < place.at + place.length; k++) {
          if (hunks.some((hunk) => hunk.a0 <= k && k < hunk.a1)) run = undefined;
          else if (run && run.at + run.length === moved(k)) run.length++;
          else next.push((run = { ...place, id: k === place.at ? place.id : newId(), at: moved(k), was: k, length: 1 }));
        }
      }
      continue;
    }

    // The old text is the one from before the first of the changes.
    const from = Math.min(a0, ...joined.map(({ at }) => at));
    const to = Math.max(a1, ...joined.map(({ at, length }) => at + length));
    const old: Unit[] = [];
    for (let k = from; k <= to; ) {
      for (const place of joined) if (!place.length && place.at === k) old.push(...place.old);
      const place = joined.find(({ at, length }) => length && at === k);
      if (place) old.push(...place.old);
      else if (k < to) old.push(before[k]);
      k += place ? place.length : 1;
    }

    // What is back to how it was is not a change.
    const start = b0 - (a0 - from);
    hunksOf(old, now.slice(start, b1 + (to - a1))).forEach((hunk, index) => {
      const at = start + hunk.b0;
      const id = (index === 0 && joined[0]?.id) || newId();
      next.push({ id, at, was: from, length: hunk.b1 - hunk.b0, old: old.slice(hunk.a0, hunk.a1), by });
    });
  }

  return next.sort((a, b) => a.at - b.at || a.length - b.length || a.was - b.was).map(({ was: _, ...place }) => place);
}

/** The places of the last version that agents changed since the first one, and not the person after them. In the order of the text. */
export function placesOf(steps: Step[], parse: (text: string) => Node): Place[] {
  let units: Unit[] = [];
  let places: Place[] = [];
  // The same steps give the same ids, so a place keeps its own while later revisions come.
  let ids = 0;
  const newId = () => String(++ids);
  steps.forEach(({ text, by }, index) => {
    const next = unitsOf(resolveReferences(parse(text)));
    if (index) places = step(places, units, next, newId, by);
    units = next;
  });

  // Removals that have come to the same spot are one place.
  return places.reduce<Place[]>((result, place) => {
    const last = result.at(-1);
    if (last && !last.length && !place.length && last.at === place.at) {
      result[result.length - 1] = { ...last, old: [...last.old, ...place.old], by: place.by.number > last.by.number ? place.by : last.by };
    } else result.push(place);
    return result;
  }, []);
}
