/** What the plugins need of a node of the page's tree. */
export type Element = {
  type: string;
  tagName?: string;
  value?: string;
  children?: Element[];
  properties?: Record<string, unknown>;
  position?: { start: { offset?: number }; end?: { offset?: number } };
};

/** The words of a to-do, without those of the lists inside it. */
const textOf = ({ value, tagName, properties, children }: Element): string => {
  if (tagName === "ul" || tagName === "ol") return "";
  return value ?? (properties?.alt as string | undefined) ?? children?.map(textOf).join("") ?? "";
};

/** A rehype plugin that lets the to-dos be ticked: each box gets a name and, in `data-at`, where the words after it are in the text. */
export function rehypeTasks() {
  const visit = (node: Element) => {
    if (node.tagName === "li") {
      // In a list with room between its items, the box is in the first paragraph.
      const parts = node.children!.flatMap((child) => (child.tagName === "p" ? child.children! : child));
      const box = parts.find(({ tagName }) => tagName === "input");
      // The box and the space after it are not from the text, so they have no position.
      const words = box && parts.slice(parts.indexOf(box)).find(({ position }) => position);
      // Without `onChange` React wants to hear that it is meant so.
      if (words) box.properties = { ...box.properties, disabled: false, readOnly: true, ariaLabel: textOf(node).trim(), dataAt: words.position!.start.offset };
    }
    node.children?.forEach(visit);
  };

  return visit;
}

/** The text with the to-do that has its words at `at` done or not. Its box is right before them, with only spaces between. */
export function tick(text: string, at: number, done: boolean): string {
  const end = text.lastIndexOf("]", at - 1);
  return text.slice(0, text.lastIndexOf("[", end) + 1) + (done ? "x" : " ") + text.slice(end);
}
