/** Shows old and new together in the text of a note: what was there, struck through, and what is there now, marked. */
import { containers, isText, look, resolveReferences, unitsOf, type Node, type Place, type Unit } from "./agent-changes";
import { common, isDefinition } from "./changes";

type Props = Record<string, string | number>;

/** An element that the text does not have, around some of its nodes. */
const element = (tag: string, props: Props, children: Node[]): Node => ({ type: "change", children, data: { hName: tag, hProperties: props } });

const setProps = (node: Node, props: Props) => void (node.data = { ...node.data, hProperties: { ...node.data?.hProperties, ...props } });

/**
 * Marks all of a block: its text where it has text, so the mark goes with the lines, and any other block as a box, such
 * as a table or code.
 */
function paint(node: Node, tag: "ins" | "del", props: Props) {
  // Nothing of it is seen where it stands.
  if (isDefinition(node)) return;
  if (isText(node)) node.children = [element(tag, props, node.children!)];
  else if (containers.includes(node.type)) node.children!.forEach((child) => paint(child, tag, props));
  else Object.assign(node, element("div", { ...props, dataBox: "" }, [{ ...node }]));
}

/** A word, a space, a sign, or what cannot be cut, such as inline code. `key` tells also how it is formatted, `node` is how it looks without that. */
type Token = { key: string; text: string; space: boolean; word: boolean; node: Node };

/** A word takes what is inside it, as in "don't", "3.5" or a date. */
const pieces = /\s+|[\p{L}\p{M}\p{N}_]+(?:['’.,:-][\p{L}\p{M}\p{N}_]+)*|./gu;

const graphemes = new Intl.Segmenter();

/** The words, spaces and signs of a text. What is seen as one character, such as a flag, is not cut. */
function split(text: string): string[] {
  const starts = new Set(Array.from(graphemes.segment(text), ({ index }) => index));
  const result: string[] = [];
  for (const { 0: piece, index } of text.matchAll(pieces)) {
    if (starts.has(index)) result.push(piece);
    else result[result.length - 1] += piece;
  }

  return result;
}

/** The inline nodes whose words are compared. All others are indivisible. */
const wrappers = ["strong", "emphasis", "delete", "link"];

function tokensOf(node: Node, format = ""): Token[] {
  if (node.type === "text") {
    return split(node.value!).map((text) => ({
      key: `${format} ${text}`,
      text,
      space: /^\s/.test(text),
      word: /[\p{L}\p{N}]/u.test(text),
      node: { type: "text", value: text },
    }));
  }
  if (node.type === "break") return [{ key: "", text: " ", space: true, word: false, node: { type: "text", value: " " } }];
  if (wrappers.includes(node.type)) {
    const inner = `${format}/${node.type}${node.url ?? ""}${node.title ?? ""}`;
    return node.children!.flatMap((child) => tokensOf(child, inner));
  }

  const text = `${node.type} ${node.value ?? node.url ?? node.identifier ?? ""} ${node.alt ?? ""}`;
  return [{ key: `${format} ${text}`, text, space: false, word: true, node }];
}

/** Beyond this the comparison costs too much, and the block is shown whole. */
const mostCompared = 4_000_000;

/** As `common`, but cheap where most is the same at both ends, as in a long text with a small change. */
function commonOfLong(a: string[], b: string[]): [number, number][] | undefined {
  let start = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start++;
  let end = 0;
  while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) end++;
  if ((a.length - start - end) * (b.length - start - end) > mostCompared) return;

  return [
    ...Array.from({ length: start }, (_, i): [number, number] => [i, i]),
    ...common(a.slice(start, a.length - end), b.slice(start, b.length - end)).map(([i, j]): [number, number] => [i + start, j + start]),
    ...Array.from({ length: end }, (_, i): [number, number] => [a.length - end + i, b.length - end + i]),
  ];
}

/**
 * Old text does nothing. A link in it is only its words, and a footnote its label, as a reference would renumber the
 * others. It has no definitions, which would win over those of the text.
 */
function unlink(node: Node): Node {
  if (node.type === "footnoteReference") return element("sup", {}, [{ type: "text", value: node.label ?? node.identifier }]);

  const children = node.children?.filter((child) => !isDefinition(child)).map(unlink);
  if (node.type === "link") return element("span", {}, children!);

  return children ? { ...node, children } : node;
}

/** The nodes of a run of old tokens, which loses its formatting. */
function plain(tokens: Token[]): Node[] {
  const nodes: Node[] = [];
  for (const { node } of tokens) {
    const last = nodes.at(-1);
    if (node.type === "text" && last?.type === "text") last.value += node.value!;
    else nodes.push(unlink({ ...node }));
  }

  return nodes;
}

/** The words that differ between two paragraphs or headings, as a change of the new one to make. None if they have too little in common. */
function compareWords(old: Node, now: Node, place: number): (() => void) | undefined {
  const before = old.children!.flatMap((child) => tokensOf(child));
  const after = now.children!.flatMap((child) => tokensOf(child));
  const a = before.flatMap((token, index) => (token.space ? [] : [index]));
  const b = after.flatMap((token, index) => (token.space ? [] : [index]));

  // How much they have in common is told by the words alone, so formatting does not count against it.
  const words = (tokens: Token[]) => tokens.filter(({ word }) => word).map(({ text }) => text);
  const alike = commonOfLong(words(before), words(after));
  const total = words(before).length + words(after).length;
  if (!alike || (total && (2 * alike.length) / total < 0.4)) return;

  // A sign that stayed alone between changed words would cut them into a mosaic.
  const pairs = commonOfLong(a.map((i) => before[i].key), b.map((j) => after[j].key))?.filter(([i, j], k, all) => {
    const alone = !(all[k - 1]?.[0] === i - 1 && all[k - 1][1] === j - 1) && !(all[k + 1]?.[0] === i + 1 && all[k + 1][1] === j + 1);
    return !alone || after[b[j]].word || i === 0 || j === 0 || i === a.length - 1 || j === b.length - 1;
  });
  if (!pairs) return;

  const changed = new Set<number>();
  const removed = new Map<number, Node>();
  let i = 0;
  let j = 0;
  for (const [x, y] of [...pairs, [a.length, b.length]]) {
    const gone = x > i ? before.slice(a[i], a[x - 1] + 1) : [];
    const start = j < b.length ? b[j] : after.length;
    if (y > j) for (let k = b[j]; k <= b[y - 1]; k++) changed.add(k);

    if (gone.length) {
      // A space where the old words would run into the new ones.
      const next = after[start];
      const lead = after[start - 1]?.word && gone[0].word;
      const trail = next && !next.space && (next.word || (y > j && gone.at(-1)!.word));
      const space: Node = { type: "text", value: " " };
      const del = element("del", { dataPlace: place, ...(y === j && { dataAlone: "" }) }, plain(gone));
      removed.set(start, element("span", { dataOld: "" }, [...(lead ? [space] : []), del, ...(trail ? [space] : [])]));
    }
    i = x + 1;
    j = y + 1;
  }
  // What differs is not in the words, as a space between signs or the title of an image: the block is shown whole.
  if (!changed.size && !removed.size) return;

  return () => {
    let index = 0;

    /** The same nodes, with the changed ones inside `ins`, as high as they can be, and the old ones put back. */
    const mark = (children: Node[]): Node[] => {
      const result: Node[] = [];
      let ins: Node | undefined;
      const put = (node: Node, isChanged: boolean) => {
        if (!isChanged) ins = undefined;
        else if (!ins) result.push((ins = element("ins", { dataNew: "", dataPlace: place }, [])));
        (isChanged ? ins!.children! : result).push(node);
      };
      const putRemoved = () => {
        const node = removed.get(index);
        if (!node) return;

        removed.delete(index);
        ins = undefined;
        result.push(node);
      };

      for (const child of children) {
        putRemoved();
        const size = tokensOf(child).length;
        const inside = Array.from({ length: size }, (_, k) => index + k);

        if (size && inside.every((k) => changed.has(k)) && !inside.slice(1).some((k) => removed.has(k))) {
          put(child, true);
          index += size;
        } else if (child.type === "text") {
          let text = "";
          let isChanged = false;
          const flush = () => text && put({ type: "text", value: text }, isChanged);
          for (const token of tokensOf(child)) {
            if (changed.has(index) !== isChanged || removed.has(index)) {
              flush();
              putRemoved();
              text = "";
              isChanged = changed.has(index);
            }
            text += token.text;
            index++;
          }
          flush();
        } else {
          if (wrappers.includes(child.type)) child.children = mark(child.children!);
          else index += size;
          put(child, false);
        }
      }

      return result;
    };

    const marked = mark(now.children!);
    const last = removed.get(index);
    now.children = last ? [...marked, last] : marked;
  };
}

const same = (a: Node, b: Node) => look(a) === look(b);

/** The paragraphs and headings to compare by word, in pairs. None if the two blocks are not built the same way. */
function leavesOf(old: Node, now: Node): [Node, Node][] | undefined {
  if (old.type !== now.type || old.depth !== now.depth || old.checked !== now.checked || old.ordered !== now.ordered) return;
  if (isText(now)) return [[old, now]];

  // Tables, code and the like are whole: they can stay, but not change.
  if (!containers.includes(now.type)) return same(old, now) ? [] : undefined;
  if (old.children!.length !== now.children!.length) return;

  const pairs = old.children!.map((child, index) => leavesOf(child, now.children![index]));
  return pairs.every(Boolean) ? (pairs as [Node, Node][][]).flat() : undefined;
}

/** Shows a changed unit word by word, if it can be. */
function compareUnit(old: Unit, now: Unit, place: number): boolean {
  if (!!old.parent.ordered !== !!now.parent.ordered) return false;

  const pairs = leavesOf(old.node, now.node)?.filter(([a, b]) => !same(a, b));
  const changes = pairs?.map(([a, b]) => compareWords(a, b, place));
  if (!changes?.length || !changes.every(Boolean)) return false;

  changes.forEach((change) => change!());
  return true;
}

/** Puts the old units before the unit `next`, or after `last`, and keeps the lists as they must be. */
function insert(root: Node, old: Unit[], last: Unit | undefined, next: Unit | undefined, props: Props) {
  const isItem = ({ node }: Unit) => node.type === "listItem";
  // A removed item stays in its list.
  const before = next && !(last && isItem(old[0]) && !isItem(next) && isItem(last)) ? next : undefined;
  const anchor = before ?? last;
  let parent = anchor?.parent ?? root;
  let index = anchor ? parent.children!.indexOf(anchor.node) + (before ? 0 : 1) : 0;

  // What is not an item cannot be between the items of a list.
  if (parent.type === "list" && old.some((unit) => !isItem(unit)) && (index === 0 || index === parent.children!.length)) {
    index = root.children!.indexOf(parent) + (index === 0 ? 0 : 1);
    parent = root;
  }

  let list: Node | undefined;
  for (const unit of old) {
    const node = unlink(structuredClone(unit.node));
    paint(node, "del", props);

    if (!isItem(unit)) {
      const wrapper = element("div", { dataOld: "", dataPlace: props.dataPlace }, [node]);
      parent.children!.splice(index++, 0, parent.type === "list" ? { type: "listItem", data: { hProperties: { dataOld: "" } }, children: [wrapper] } : wrapper);
      continue;
    }

    setProps(node, { dataOld: "", dataPlace: props.dataPlace });
    if (parent.type === "list") {
      // Loose or tight, and with check boxes or without, the list stays as it is.
      node.spread = !!parent.spread || parent.children!.some(({ spread }) => spread);
      if (!parent.children!.some(({ checked }) => typeof checked === "boolean")) node.checked = null;
      parent.children!.splice(index++, 0, node);
    } else if (list && parent.children![index - 1] === list) {
      list.children!.push(node);
    } else {
      list = { type: "list", ordered: unit.parent.ordered, spread: unit.parent.spread, children: [node] };
      parent.children!.splice(index++, 0, list);
    }
  }
}

/**
 * A remark plugin that puts the places into the text. All that the text did not have has `data-old`, what is new has
 * `data-new`, and each marked element has the number of its place in `data-place`. `data-alone` is old text with nothing
 * in its stead.
 */
export function remarkReview(places: Place[]) {
  return (tree: Node) => {
    const units = unitsOf(resolveReferences(tree));
    const body = units.filter(({ parent }) => parent.type !== "footnoteDefinition").length;

    // The old items put back would shift the numbers of those after them.
    for (const list of tree.children!) if (list.ordered) list.children!.forEach((item, index) => setProps(item, { value: (list.start ?? 1) + index }));

    places.forEach(({ at, length, old }, place) => {
      const now = units.slice(at, at + length);
      if (old.length === 1 && now.length === 1 && compareUnit(old[0], now[0], place)) return setProps(now[0].node, { dataPlace: place });

      for (const { node } of now) {
        const isItem = node.type === "listItem";
        paint(node, "ins", { dataNew: "", dataPlace: place });
        if (isItem) setProps(node, { dataPlace: place });
      }
      // Text removed at the end of the body goes there, and not among the footnotes.
      if (old.length) insert(tree, old, units[at - 1], at === body && !length ? undefined : units[at], { dataPlace: place, ...(!length && { dataAlone: "" }) });
    });
  };
}
