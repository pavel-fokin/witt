import { createContext, useContext, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useLocation } from "react-router";
import type { NoteSummary } from "../api";
import { moveFocus } from "../focus";
import { useArrival } from "../hooks/use-handover";
import { useRoot } from "../loaders";
import { placeAmong } from "../views";
import { cross, Icon } from "./icon";

/** Stands among the chosen tags for "has no tags". No tag is empty. */
export const untagged = "";

/**
 * The tags chosen, as they were pressed, and the order in which the row offers tags, which the first chosen one fixes.
 * `made` counts the choices made anew.
 */
type Choice = { chosen: string[]; order: string[]; made: number };

type FilterState = Choice & {
  /** Shows the notes with these tags alone, or without any all notes. */
  choose: (tags: string[]) => void;
  /** Adds a tag to the chosen ones, or removes it. */
  toggle: (tag: string) => void;
};

const Filter = createContext<FilterState>(null!);

export const useFilter = () => useContext(Filter);

/** Keeps the chosen tags while the person goes from note to note. A reload forgets them, so that no note looks lost the next day. */
export function FilterProvider({ children }: { children: React.ReactNode }) {
  const { notes } = useRoot();
  const [choice, setChoice] = useState<Choice>({ chosen: [], order: [], made: 0 });

  // A tag that comes to share notes after the choice goes to the end of the row, and nothing else moves.
  const added = orderFrom(notes, choice.chosen).filter((tag) => !choice.order.includes(tag));
  if (added.length > 0) setChoice({ ...choice, order: [...choice.order, ...added] });

  const change = (chosen: string[], order = orderFrom(notes, chosen), made = choice.made) => {
    setChoice({ chosen, order, made });
    window.scrollTo(0, 0);
  };

  // The tags of a view stand together at the start of the row, whatever they share.
  const choose = (tags: string[]) => change(tags, [...new Set([...tags, ...orderFrom(notes, tags)])], choice.made + 1);

  const toggle = (tag: string) => {
    const { chosen, order } = choice;
    const next = chosen.includes(tag) ? chosen.filter((t) => t !== tag) : [...chosen, tag];
    change(next, next[0] === chosen[0] ? order : undefined);
  };

  return <Filter value={{ ...choice, choose, toggle }}>{children}</Filter>;
}

/**
 * Makes a choice that was made on another page. It comes after ScrollRestoration, so the top it goes to wins over the place the list was left at. A step back
 * or a reload makes no choice again.
 */
export function ChoiceOnArrival() {
  const { choose } = useFilter();
  const { choose: arrived } = useArrival();
  const { key } = useLocation();

  useLayoutEffect(() => {
    if (arrived === undefined) return;

    choose(arrived);
    focusHeading();
  }, [key]);

  return null;
}

/** The first chosen tag, then the tags of its notes, by how many notes share them. A chosen one is in it even if none does. */
function orderFrom(notes: NoteSummary[], chosen: string[]): string[] {
  if (chosen.length === 0) return [];

  const [first, ...rest] = chosen;
  const uses = countTags(notes);
  const shared = countTags(withTags(notes, [first]));
  shared.delete(first);
  shared.delete(untagged);
  const others = [...shared.keys()].sort((a, b) => shared.get(b)! - shared.get(a)! || uses.get(b)! - uses.get(a)! || a.localeCompare(b));

  return [first, ...others, ...rest.filter((tag) => !shared.has(tag))];
}

/** The notes that have all the tags. */
export const withTags = (notes: NoteSummary[], tags: string[]) =>
  notes.filter((note) => tags.every((tag) => (tag === untagged ? note.tags.length === 0 : note.tags.includes(tag))));

export function useFilteredNotes(): NoteSummary[] {
  const { notes } = useRoot();
  const { chosen } = useFilter();

  return withTags(notes, chosen);
}

/** Where the chosen tags are among the saved views. */
export const useViews = () => placeAmong(useRoot().views, useFilter().chosen);

/** What the list is called: by its view, or as all notes. Tags that are no view give it no name. */
export function useListName(): string | undefined {
  const { chosen } = useFilter();
  const { current } = useViews();

  return chosen.length === 0 ? "All notes" : current?.name;
}

/** A note without tags counts under `untagged`. */
export function countTags(notes: NoteSummary[]): Map<string, number> {
  const uses = new Map<string, number>();
  for (const { tags } of notes) {
    for (const tag of tags.length > 0 ? tags : [untagged]) uses.set(tag, (uses.get(tag) ?? 0) + 1);
  }

  return uses;
}

export const nameOf = (tag: string) => (tag === untagged ? "Untagged" : tag);

export const countNotes = (count: number) => (count === 1 ? "1 note" : `${count} notes`);

/** The number alone for the eye, and what it counts for a screen reader. */
export const NoteCount = ({ count }: { count: number }) => (
  <>
    {count}
    <span className="sr-only">{count === 1 ? " note" : " notes"}</span>
  </>
);

const headingId = "list-heading";

export const focusHeading = () => moveFocus(document.getElementById(headingId));

/** The name of the view, how many notes the list has, or that it has them all. The focus goes here after a choice. */
export function ListHeading() {
  const { current } = useViews();
  const name = useListName();
  const found = useFilteredNotes().length;
  const count = countNotes(found);

  return (
    <>
      <h1 id={headingId} tabIndex={-1} className="min-w-0 truncate rounded-md px-1 text-xl font-semibold tracking-tight">
        {name ?? count}
      </h1>
      {current && (
        <span aria-hidden className="flex-none text-sm text-faint tabular-nums">
          {found}
        </span>
      )}
      <p role="status" className="sr-only">
        {count}
      </p>
    </>
  );
}

/** For a row of buttons of which a poll can take away the one that has the focus: the heading then gets it. */
export function useKeptFocus() {
  const focused = useRef(false);

  // React says nothing of a blur that it causes itself.
  useLayoutEffect(() => {
    if (!focused.current || document.activeElement !== document.body) return;

    focused.current = false;
    focusHeading();
  });

  return { onFocus: () => void (focused.current = true), onBlur: () => void (focused.current = false) };
}

/** With this many notes or fewer under one tag there is nothing to narrow. */
const few = 10;

/** While something is chosen: the chosen tags, and those that narrow the list further. */
export function TagRow() {
  const { chosen, order, made, toggle } = useFilter();
  const { notes } = useRoot();
  const found = useFilteredNotes();
  const row = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState(false);

  const seen = useRef<HTMLDivElement>(null);
  const keepsFocus = useKeptFocus();

  const measure = () => {
    const { scrollLeft, clientWidth, scrollWidth } = row.current!;
    setMore(scrollLeft + clientWidth < scrollWidth - 4);
  };

  // The tags and the width can change at any time.
  useLayoutEffect(() => {
    if (!row.current) return;

    const observer = new ResizeObserver(measure);
    observer.observe(row.current);
    // A row that has just come, as after a visit to a note, shows the last chosen tag, clear of the fade.
    if (seen.current !== row.current) {
      seen.current = row.current;
      const last = row.current.querySelector(`[data-tag="${chosen.at(-1)}"]`);
      if (last) row.current.scrollLeft += Math.max(0, last.getBoundingClientRect().right - row.current.getBoundingClientRect().right + 48);
    }
    measure();
    return () => observer.disconnect();
  });

  if (chosen.length === 0) return null;

  const shown = chosen.length === 1 && found.length <= few ? chosen : order;
  const uses = countTags(found);
  // No count of a chip is more than this one, so its digits, or two, give the room for a number that does not change with the choice.
  const most = countTags(withTags(notes, chosen.slice(0, 1)));

  const press = (tag: string, button: HTMLButtonElement) => {
    flushSync(() => toggle(tag));
    // A tag that is gone would take the focus with it.
    if (!button.isConnected) focusHeading();
  };

  return (
    <div
      // A choice made anew starts at the start of the row.
      key={`${made} ${order[0]}`}
      ref={row}
      role="group"
      aria-label="Narrow by tag"
      onScroll={measure}
      {...keepsFocus}
      // The fade says that there is more to the side.
      data-more={more || undefined}
      className="flex scroll-px-10 gap-1.5 overflow-x-auto px-3 py-1 [scrollbar-width:none] data-more:[mask-image:linear-gradient(to_right,black_calc(100%-3rem),transparent)]"
    >
      {shown.map((tag) => {
        const on = chosen.includes(tag);
        const count = uses.get(tag) ?? 0;
        const all = [...chosen, tag].map(nameOf).join(" and ");
        // Not `disabled`, which would take the focus when a poll fades the chip.
        const faded = !on && count === 0;

        return (
          <button
            key={tag}
            type="button"
            data-tag={tag}
            aria-disabled={faded || undefined}
            aria-label={on ? `Remove ${nameOf(tag)}` : `Narrow to ${all}, ${countNotes(count)}`}
            onClick={(event) => !faded && press(tag, event.currentTarget)}
            className={`${chip} ${on ? "border-text bg-text text-bg" : "border-border text-muted not-aria-disabled:hover:border-faint not-aria-disabled:active:bg-selected aria-disabled:opacity-40 aria-disabled:forced-colors:border-[GrayText] aria-disabled:forced-colors:text-[GrayText]"}`}
          >
            <span className="max-w-48 truncate">{nameOf(tag)}</span>
            {/* The number and the cross take the same room. */}
            <span className="flex justify-center text-xs tabular-nums" style={{ width: `${Math.max(2, String(most.get(tag) ?? 0).length)}ch` }}>
              {on ? <Icon d={cross} className="size-3" /> : <span className="text-faint">{count > 0 && count}</span>}
            </span>
          </button>
        );
      })}
    </div>
  );
}

const chip =
  "flex h-11 min-w-11 flex-none cursor-pointer items-center justify-center gap-1.5 rounded-md border px-3 text-sm -outline-offset-2! aria-disabled:cursor-default pointer-fine:h-7 pointer-fine:min-w-0 pointer-fine:px-2.5 pointer-fine:text-xs";
