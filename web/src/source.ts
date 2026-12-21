/** The text as a textarea has it: every line ends with "\n". */
export const shownSource = (text: string) => text.replace(/\r\n?/g, "\n");

/**
 * Puts what was changed in a textarea into the text that it shows. Only the changed part is replaced, so the other lines
 * keep their own endings. New lines end as those of the note do.
 */
export function spliceSource(original: string, value: string): string {
  const shown = shownSource(original);
  let head = 0;
  while (head < shown.length && shown[head] === value[head]) head++;
  let tail = 0;
  while (tail < Math.min(shown.length, value.length) - head && shown.at(-1 - tail) === value.at(-1 - tail)) tail++;

  /** Where a place in what is shown is in the original. */
  const placeOf = (offset: number) => {
    let place = 0;
    for (let i = 0; i < offset; i++) place += original.startsWith("\r\n", place) ? 2 : 1;
    return place;
  };
  const added = value.slice(head, value.length - tail);
  const ending = original.includes("\r\n") ? "\r\n" : "\n";
  // A "\r" right before a "\n" would be read as one ending, and these are two.
  const join = (before: string, after: string) => (before.endsWith("\r") && after.startsWith("\n") ? `${before}\n${after}` : before + after);
  return join(join(original.slice(0, placeOf(head)), added.replaceAll("\n", ending)), original.slice(placeOf(shown.length - tail)));
}
