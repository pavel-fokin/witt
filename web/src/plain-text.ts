/** A note as plain text, for a message or a letter: what the page shows, without the markdown. */
import { resolveReferences, type Node } from "./agent-changes";
import { parse } from "./components/markdown";
import { moreBlankLines } from "./lines";
import { linksItself, pageOf, saysAddress } from "./note-links";
import { shownSource } from "./source";
import { tag } from "./tags";

const isTags = (line: string) => line.trim() !== "" && line.replace(tag, "").trim() === "";

/** Without the lines that have only tags: they are for finding the note here. A note of nothing else stays as it is. */
export function plainText(content: string): string {
  const source = shownSource(content);
  let text = "";
  let end = 0;
  for (const node of resolveReferences(parse(source)).children!) {
    const { start, end: next } = node.position!;
    const shown = block(node);
    if (!shown) continue;

    text += (text && "\n".repeat(2 + moreBlankLines(source, end, start.offset!).length)) + shown;
    end = next.offset!;
  }
  return text || content;
}

const blocks = (node: Node) => node.children!.map(block).filter(Boolean).join("\n\n");

function block(node: Node): string {
  switch (node.type) {
    case "paragraph":
      return paragraph(node);
    case "list":
      return list(node);
    case "blockquote":
      return quote(blocks(node));
    case "table":
      return node.children!.map((row) => row.children!.map(inline).join("\t")).join("\n");
    case "thematicBreak":
      return "---";
    case "footnoteDefinition":
      return `[${node.label}] ${blocks(node)}`;
    case "definition":
      return "";
    default:
      return inline(node);
  }
}

const quote = (text: string) => text && text.replace(/^(?=.)/gm, "> ").replace(/^$/gm, ">");

function list(node: Node): string {
  const items = node.children!.map((item, index) => {
    const marker = node.ordered ? `${(node.start ?? 1) + index}. ` : "- ";
    const box = item.checked == null ? "" : item.checked ? "[x] " : "[ ] ";
    // A tag right after the marker is what the item says.
    const texts = item.children!.map((child, at) => (at === 0 && child.type === "paragraph" ? paragraph(child, true) : block(child)));
    const text = texts.filter(Boolean).join(item.spread ? "\n\n" : "\n");
    return `${marker}${box}${text.replace(/\n(?=.)/g, `\n${" ".repeat(marker.length)}`)}`;
  });
  return items.join(node.spread ? "\n\n" : "\n");
}

function paragraph({ children = [] }: Node, keepFirst = false): string {
  const ends = (node?: Node) => !node || node.type === "break";
  const texts = children.map((node, at) => {
    if (node.type !== "text") return inline(node);

    const lines = node.value!.split("\n");
    const kept = lines.filter((line, index) => {
      if (keepFirst && at === 0 && index === 0) return true;
      const whole = (index > 0 || ends(children[at - 1])) && (index < lines.length - 1 || ends(children[at + 1]));
      return !whole || !isTags(line);
    });
    // Those of a list or a quote, which the page shows as one.
    return kept.join(" ");
  });
  // A dropped line leaves the breaks around it.
  return texts.join("").replace(/\n{2,}/g, "\n").trim();
}

/** The page shows a line break in the markdown as a space. */
const oneLine = (text: string) => text.replace(/\n/g, " ");

function inline(node: Node): string {
  const words = node.children?.map(inline).join("") ?? "";
  switch (node.type) {
    case "text":
    case "inlineCode":
      return oneLine(node.value!);
    // Two prices in a line are a formula too, and would lose their signs.
    case "inlineMath":
      return `$${oneLine(node.value!)}$`;
    case "break":
      return "\n";
    case "link":
      return link(words, node.url!);
    case "image":
      return named(oneLine(node.alt ?? ""), node.url!);
    case "footnoteReference":
      return `[${node.label}]`;
    default:
      return node.value ?? words;
  }
}

function link(words: string, url: string): string {
  // The address of a note leads nowhere outside witt.
  if ((words && pageOf(url)) || linksItself(words, url)) return words;
  return saysAddress(words, url) ? url : named(words, url);
}

const named = (words: string, url: string) => (words && url ? `${words} (${url})` : words || url);
