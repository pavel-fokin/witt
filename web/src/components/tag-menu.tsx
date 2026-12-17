import { useEffectEvent, useId, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import type { NoteSummary } from "../api";
import { useRoot } from "../loaders";
import { completeTag, takeKeys, textBox, typedTag, watchText, whereIs, type TypedTag } from "../rich-text";

/**
 * The tags of the other notes that start with the one being typed. This note may have been saved in the middle of a
 * tag, and then the piece counts as a tag of it. Stands in the positioned box that the text is in.
 */
export function TagMenu({ noteId }: { noteId?: string }) {
  const { notes } = useRoot();
  const typed = useSyncExternalStore(watchText, typedTag);
  // The place of the tag that the menu was closed for. It stays closed while that tag is typed on.
  const [closed, setClosed] = useState<number>();
  if (!typed && closed !== undefined) setClosed(undefined);

  if (!typed || typed.from === closed) return null;

  const tags = tagsFor(
    typed.text.toLowerCase(),
    notes.filter((note) => note.id !== noteId),
  );
  // The key starts again from the first tag after every letter.
  return tags.length > 0 && <Menu key={typed.text} typed={typed} tags={tags} onClose={() => setClosed(typed.from)} />;
}

/** The most used first. A whole tag gets none, so that Enter after it is a new line and not a longer tag. */
function tagsFor(start: string, notes: NoteSummary[]): string[] {
  const uses = new Map<string, number>();
  for (const tag of notes.flatMap((note) => note.tags)) uses.set(tag, (uses.get(tag) ?? 0) + 1);
  if (uses.has(start)) return [];

  return [...uses.keys()]
    .filter((tag) => tag.startsWith(start))
    .sort((a, b) => uses.get(b)! - uses.get(a)! || a.localeCompare(b))
    .slice(0, 5);
}

function Menu({ typed, tags, onClose }: { typed: TypedTag; tags: string[]; onClose: () => void }) {
  const id = useId();
  const menu = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(0);

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    if (event.shiftKey || event.metaKey || event.ctrlKey || event.altKey) return false;

    if (event.key === "ArrowDown") setActive((active + 1) % tags.length);
    else if (event.key === "ArrowUp") setActive((active + tags.length - 1) % tags.length);
    else if (event.key === "Enter" || event.key === "Tab") completeTag(tags[active] ?? tags[0]);
    else if (event.key === "Escape") onClose();
    else return false;

    return true;
  });
  useLayoutEffect(() => takeKeys((event) => onKey(event)), []);

  // Under the #, or over it when the window, or the keyboard of a phone, leaves no room below.
  const place = useEffectEvent(() => {
    const { style, offsetParent, offsetWidth, offsetHeight } = menu.current!;
    const box = offsetParent!.getBoundingClientRect();
    const hash = whereIs(typed.from);
    const seen = window.visualViewport!;
    const under = hash.bottom + 4;
    const over = hash.top - 4 - offsetHeight;
    const header = seen.offsetTop + 60;
    const fits = under + offsetHeight <= seen.offsetTop + seen.height || over < header;

    style.top = `${(fits ? under : over) - box.top}px`;
    style.left = `${Math.max(0, Math.min(hash.left - box.left, box.width - offsetWidth - 16))}px`;
  });
  useLayoutEffect(() => place(), []);

  // The focus stays in the text, so the text tells a screen reader which tag is chosen.
  useLayoutEffect(() => {
    const told = { "aria-autocomplete": "list", "aria-controls": id, "aria-activedescendant": `${id}-${active}` };
    for (const [name, value] of Object.entries(told)) textBox.setAttribute(name, value);

    return () => Object.keys(told).forEach((name) => textBox.removeAttribute(name));
  }, [id, active]);

  return (
    <div
      ref={menu}
      id={id}
      role="listbox"
      aria-label="Tags"
      // The text keeps the focus, and a phone its keyboard.
      onMouseDown={(event) => event.preventDefault()}
      className="absolute z-10 max-w-64 min-w-40 rounded-md border border-border bg-surface p-1"
    >
      {tags.map((tag, index) => (
        <button
          key={tag}
          id={`${id}-${index}`}
          type="button"
          role="option"
          aria-selected={index === active}
          tabIndex={-1}
          onClick={() => completeTag(tag)}
          onPointerMove={() => setActive(index)}
          className="block h-11 w-full cursor-pointer truncate rounded-md px-3 text-left text-sm aria-selected:bg-border/50 pointer-fine:h-8"
        >
          #{tag}
        </button>
      ))}
    </div>
  );
}
