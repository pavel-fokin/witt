import { useEffectEvent, useId, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import type { NoteSummary } from "../api";
import { useRoot } from "../loaders";
import { completeLink, completeTag, takeKeys, textBox, typedHere, watchText, whereIs, type Typed } from "../rich-text";

type Option = { id: string; label: string; choose: () => void };
type Offer = { label: string; at: Typed; options: Option[] };

/**
 * What can finish the tag or the link being typed: the tags of the other notes, or the notes themselves after [[. This
 * note may have been saved in the middle of a tag, and then the piece counts as a tag of it. Stands in the positioned
 * box that the text is in.
 */
export function TypingMenu({ noteId }: { noteId?: string }) {
  const { notes } = useRoot();
  const typed = useSyncExternalStore(watchText, typedHere);
  // The place of what the menu was closed for. It stays closed while that is typed on.
  const [closed, setClosed] = useState<number>();
  if (!typed && closed !== undefined) setClosed(undefined);

  if (!typed) return null;

  const others = notes.filter((note) => note.id !== noteId);
  const offers: Offer[] = [];
  if (typed.note) {
    const options = notesFor(typed.note.text, others).map((note) => ({ id: note.id, label: note.title, choose: () => completeLink(note) }));
    offers.push({ label: "Notes", at: typed.note, options });
  }
  if (typed.tag) {
    const options = tagsFor(typed.tag.text, others).map((tag) => ({ id: tag, label: `#${tag}`, choose: () => completeTag(tag) }));
    offers.push({ label: "Tags", at: typed.tag, options });
  }

  const offer = offers.find(({ options }) => options.length > 0);
  if (!offer || offer.at.from === closed) return null;

  // The key starts again from the first option after every letter.
  return <Menu key={`${offer.label} ${offer.at.text}`} {...offer} onClose={() => setClosed(offer.at.from)} />;
}

/** The most used first. A whole tag gets none, so that Enter after it is a new line and not a longer tag. */
function tagsFor(text: string, notes: NoteSummary[]): string[] {
  const start = text.toLowerCase();
  const uses = new Map<string, number>();
  for (const tag of notes.flatMap((note) => note.tags)) uses.set(tag, (uses.get(tag) ?? 0) + 1);
  if (uses.has(start)) return [];

  return [...uses.keys()]
    .filter((tag) => tag.startsWith(start))
    .sort((a, b) => uses.get(b)! - uses.get(a)! || a.localeCompare(b))
    .slice(0, 5);
}

/** Those with all the words in the title, the last changed first. */
function notesFor(text: string, notes: NoteSummary[]): NoteSummary[] {
  const words = text.toLowerCase().split(/\s+/);

  return notes.filter(({ title }) => words.every((word) => title.toLowerCase().includes(word))).slice(0, 5);
}

function Menu({ label, at, options, onClose }: Offer & { onClose: () => void }) {
  const id = useId();
  const menu = useRef<HTMLDivElement>(null);
  // By its id: the notes change places when one of them is saved.
  const [chosen, setChosen] = useState<string>();
  const active = Math.max(0, options.findIndex((option) => option.id === chosen));
  const setActive = (index: number) => setChosen(options[index].id);

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    if (event.shiftKey || event.metaKey || event.ctrlKey || event.altKey) return false;

    if (event.key === "ArrowDown") setActive((active + 1) % options.length);
    else if (event.key === "ArrowUp") setActive((active + options.length - 1) % options.length);
    else if (event.key === "Enter" || event.key === "Tab") options[active].choose();
    else if (event.key === "Escape") onClose();
    else return false;

    return true;
  });
  useLayoutEffect(() => takeKeys((event) => onKey(event)), []);

  // Under the # or the [[, or over it when the window, or the keyboard of a phone, leaves no room below.
  const place = useEffectEvent(() => {
    const { style, offsetParent, offsetWidth, offsetHeight } = menu.current!;
    const box = offsetParent!.getBoundingClientRect();
    const start = whereIs(at.from);
    const seen = window.visualViewport!;
    const under = start.bottom + 4;
    const over = start.top - 4 - offsetHeight;
    const header = seen.offsetTop + 60;
    const fits = under + offsetHeight <= seen.offsetTop + seen.height || over < header;

    style.top = `${(fits ? under : over) - box.top}px`;
    style.left = `${Math.max(0, Math.min(start.left - box.left, box.width - offsetWidth - 16))}px`;
  });
  useLayoutEffect(() => place(), []);

  // The focus stays in the text, so the text tells a screen reader which option is chosen.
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
      aria-label={label}
      // The text keeps the focus, and a phone its keyboard.
      onMouseDown={(event) => event.preventDefault()}
      className="absolute z-10 max-w-64 min-w-40 rounded-md border border-border bg-surface p-1"
    >
      {options.map((option, index) => (
        <button
          key={option.id}
          id={`${id}-${index}`}
          type="button"
          role="option"
          aria-selected={index === active}
          tabIndex={-1}
          onClick={option.choose}
          onPointerMove={() => setActive(index)}
          className="block h-11 w-full cursor-pointer truncate rounded-md px-3 text-left text-sm aria-selected:bg-border/50 pointer-fine:h-8"
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}
