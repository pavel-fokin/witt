import { useEffect, useEffectEvent, useId, useLayoutEffect, useState, useSyncExternalStore } from "react";
import type { NoteSummary } from "../api";
import { useRoot } from "../loaders";
import { findNotes } from "../note-links";
import { completeLink, completeTag, takeEscape, takeKeys, textBox, typedHere, watchText, type Typed } from "../rich-text";
import { BesideText } from "./beside-text";

type Option = { id: string; label: string; choose: () => void };
/** `none` is said when there are no options. Without it nothing is. */
type Offer = { label: string; at: Typed; options: Option[]; none?: string; width: string };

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
    const options = findNotes(typed.note.text, others).map((note) => ({ id: note.id, label: note.title, choose: () => completeLink(note) }));
    offers.push({ label: "Notes", at: typed.note, options, none: "No notes found", width: "w-96 max-w-[calc(100%-3rem)]" });
  }
  if (typed.tag) {
    const options = tagsFor(typed.tag.text, others).map((tag) => ({ id: tag, label: `#${tag}`, choose: () => completeTag(tag) }));
    offers.push({ label: "Tags", at: typed.tag, options, width: "max-w-64 min-w-40" });
  }

  const offer = offers.find(({ options }) => options.length > 0) ?? offers.find(({ none }) => none);
  if (!offer || offer.at.from === closed) return null;

  // The key starts again from the first option after every letter.
  const Found = offer.options.length > 0 ? Menu : NoneFound;
  return <Found key={`${offer.label} ${offer.at.text}`} {...offer} onClose={() => setClosed(offer.at.from)} />;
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

/** Takes no Enter: what is typed may be no link at all. */
function NoneFound({ at, none, onClose }: Offer & { onClose: () => void }) {
  const close = useEffectEvent(onClose);
  useLayoutEffect(() => takeEscape(() => close()), []);

  return (
    <BesideText from={at.from} role="status" className="px-4 py-2 text-sm text-faint">
      {none}
    </BesideText>
  );
}

function Menu({ label, at, options, width, onClose }: Offer & { onClose: () => void }) {
  const id = useId();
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

  // Not at first: only the choice of the person moves the list.
  useEffect(() => {
    if (chosen) document.getElementById(`${id}-${active}`)?.scrollIntoView({ block: "nearest" });
  }, [id, chosen, active]);

  // The focus stays in the text, so the text tells a screen reader which option is chosen.
  useLayoutEffect(() => {
    const told = { "aria-autocomplete": "list", "aria-controls": id, "aria-activedescendant": `${id}-${active}` };
    for (const [name, value] of Object.entries(told)) textBox.setAttribute(name, value);

    return () => Object.keys(told).forEach((name) => textBox.removeAttribute(name));
  }, [id, active]);

  return (
    <BesideText
      from={at.from}
      id={id}
      role="listbox"
      aria-label={label}
      className={`scroll-list max-h-60 overflow-y-auto overscroll-contain ${width}`}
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
          className="flex min-h-11 w-full cursor-pointer items-center rounded-md px-3 py-1.5 text-left text-base aria-selected:bg-border/50 pointer-fine:min-h-8 pointer-fine:text-sm"
        >
          <span className="line-clamp-2 min-w-0 wrap-anywhere">{option.label}</span>
        </button>
      ))}
    </BesideText>
  );
}
