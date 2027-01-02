import { createContext, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useLocation, useNavigate, useNavigationType, useRevalidator } from "react-router";
import type { NoteSummary } from "../api";
import { useArrival, type Handover } from "../hooks/use-handover";
import { addressOf, isSharedList, keepList, listBefore, shared, tagsIn, untagged } from "../lists";
import { useRoot } from "../loaders";
import { isShared } from "../sharing";
import { cross, Icon } from "./icon";
import { focusHeading, Heading } from "./page-heading";

/**
 * The tags chosen, as they were pressed, and the order in which the row offers tags, which the first chosen one fixes. Without one the
 * most used tags come first.
 * `made` counts the choices made anew, and `entry` is the one in the history that this is the choice of.
 */
type Choice = { chosen: string[]; order: string[]; made: number; entry?: string };

type FilterState = Omit<Choice, "entry"> & {
  /** Goes to the list of the notes with these tags alone, or without any of all notes. */
  choose: (tags: string[]) => void;
  /** Adds a tag to the chosen ones, or removes it. It is no step to come back from. */
  toggle: (tag: string) => void;
};

const Filter = createContext<FilterState>(null!);

export const useFilter = () => useContext(Filter);

const isSame = (one: string[], other: string[]) => one.length === other.length && one.every((tag, place) => tag === other[place]);

/** The chosen tags are those in the address of the list. On any other page they are those of the list that it was opened from. */
export function FilterProvider({ children }: { children: React.ReactNode }) {
  const { notes } = useRoot();
  const { pathname, search, hash, key } = useLocation();
  const stepped = useNavigationType() === "POP";
  const { choice: how } = useArrival();
  const navigate = useNavigate();
  const revalidator = useRevalidator();
  const [choice, setChoice] = useState<Choice>({ chosen: [], order: [], made: 0 });
  const { chosen, order, made } = choice;
  const inList = pathname === "/";
  // The page that a tab starts with has no key of its own, and neither has a place in a note that a footnote leads to.
  const entry = key === "default" ? pathname + search + hash : key;
  const loading = useRef(false);

  if (choice.entry !== entry) {
    const next = inList ? tagsIn(search) : stepped ? (listBefore(entry) ?? chosen) : chosen;

    if (how === "by chip" || (!how && isSame(next, chosen))) {
      // The row of all notes has no first tag to keep its order for, so it is put in order at each arrival.
      setChoice({ chosen: next, order: next.length > 0 && next[0] === chosen[0] ? order : orderFrom(notes, next), made, entry });
    } else {
      // The tags of a view stand together at the start of the row, whatever they share.
      setChoice({ chosen: next, order: [...new Set([...next, ...orderFrom(notes, next)])], made: made + 1, entry });
    }
  } else {
    // A tag that comes to share notes after the choice goes to the end of the row, and nothing else moves.
    const added = orderFrom(notes, chosen).filter((tag) => !order.includes(tag));
    if (added.length > 0) setChoice({ ...choice, order: [...order, ...added] });
  }

  useEffect(() => {
    if (!inList) keepList(entry, chosen);
    // The move from list to list has cut short what was loading, as after a view was saved.
    else if (loading.current) revalidator.revalidate();
  }, [entry]);

  useEffect(() => {
    loading.current = inList && revalidator.state === "loading";
  });

  const go = (tags: string[], how: Handover["choice"], replace: boolean) => {
    // At once: from list to list nothing is loaded.
    navigate(addressOf(tags), { replace, state: { choice: how } satisfies Handover, flushSync: true, defaultShouldRevalidate: false });
  };

  // The list that is there already is no step.
  const choose = (tags: string[]) => go(tags, "anew", inList && isSame(tags, chosen));
  const toggle = (tag: string) => go(chosen.includes(tag) ? chosen.filter((t) => t !== tag) : [...chosen, tag], "by chip", true);

  return <Filter value={{ chosen, order, made, choose, toggle }}>{children}</Filter>;
}

/**
 * Shows the list of a new choice from its top. It comes after ScrollRestoration, so the top wins over the place where the list was left before. A step back
 * or a reload is no choice.
 */
export function ChoiceOnArrival() {
  const { choice } = useArrival();
  const { key, pathname } = useLocation();
  const before = useRef(pathname);

  useLayoutEffect(() => {
    const fromList = before.current === "/";
    before.current = pathname;
    if (!choice) return;

    window.scrollTo(0, 0);
    if (!fromList) focusHeading();
  }, [key]);

  return null;
}

/** The address of the list that the person is in, or came from. */
export const useListAddress = () => addressOf(useFilter().chosen);

/**
 * The first chosen tag, then the tags of its notes, by how many notes share them. A chosen one is in it even if none does.
 * Without a choice, all tags by how many notes have them.
 */
function orderFrom(notes: NoteSummary[], chosen: string[]): string[] {
  const first = chosen.slice(0, 1);
  const uses = countTags(notes);
  const together = countTags(withTags(notes, first));
  together.delete(untagged);
  const others = [...together.keys()].sort((a, b) => together.get(b)! - together.get(a)! || uses.get(b)! - uses.get(a)! || a.localeCompare(b));

  return [...new Set([...first, ...others, ...chosen])];
}

/** The notes that have all the tags. */
export const withTags = (notes: NoteSummary[], tags: string[]) =>
  notes.filter((note) => tags.every((tag) => (tag === untagged ? note.tags.length === 0 : tag === shared ? isShared(note) : note.tags.includes(tag))));

export function useFilteredNotes(): NoteSummary[] {
  const { notes } = useRoot();
  const { chosen } = useFilter();

  return withTags(notes, chosen);
}

/** Choosing the same tags in any order opens the same view. */
export function useCurrentView() {
  const { views } = useRoot();
  const { chosen } = useFilter();
  return views.find((view) => view.tags.length === chosen.length && view.tags.every((tag) => chosen.includes(tag)));
}

/** What the list is called: by its view, or as all or the shared notes. Tags that are no view give it no name. */
export function useListName(): string | undefined {
  const { chosen } = useFilter();
  const current = useCurrentView();

  return chosen.length === 0 ? "All notes" : isSharedList(chosen) ? nameOf(shared) : current?.name;
}

/** A note without tags counts under `untagged`. */
export function countTags(notes: NoteSummary[]): Map<string, number> {
  const uses = new Map<string, number>();
  for (const { tags } of notes) {
    for (const tag of tags.length > 0 ? tags : [untagged]) uses.set(tag, (uses.get(tag) ?? 0) + 1);
  }

  return uses;
}

/** The tags without `untagged`, the most used first. */
export const mostUsed = (uses: Map<string, number>) =>
  [...uses.keys()].filter((tag) => tag !== untagged).sort((a, b) => uses.get(b)! - uses.get(a)! || a.localeCompare(b));

export const nameOf = (tag: string) => (tag === untagged ? "Untagged" : tag === shared ? "Shared" : tag);

export const countNotes = (count: number) => (count === 1 ? "1 note" : `${count} notes`);

/** The number alone for the eye, and what it counts for a screen reader. */
export const Count = ({ count, of = "note" }: { count: number; of?: "note" | "tag" }) => (
  <>
    {count}
    <span className="sr-only">{` ${of}${count === 1 ? "" : "s"}`}</span>
  </>
);

/** The name of the list and how many notes it has, or only how many. The focus goes here after a choice. */
export function ListHeading() {
  const name = useListName();
  const found = useFilteredNotes().length;
  const count = countNotes(found);

  return (
    <>
      <Heading>{name ?? count}</Heading>
      {name && (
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

/** The chosen tags and those that narrow the list further or, while nothing is chosen, all tags. */
export function TagRow() {
  const { chosen, order, made, choose, toggle } = useFilter();
  const { notes } = useRoot();
  const found = useFilteredNotes();
  const row = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState(false);

  const seen = useRef<HTMLDivElement>(null);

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
      const last = chosen.length > 0 && row.current.querySelector(`[data-tag="${CSS.escape(chosen.at(-1)!)}"]`);
      if (last) row.current.scrollLeft += Math.max(0, last.getBoundingClientRect().right - row.current.getBoundingClientRect().right + 48);
    }
    measure();
    return () => observer.disconnect();
  });

  if (order.length === 0) return null;

  const uses = countTags(found);
  // No count of a chip is more than this one, so its digits, or two, give the room for a number that does not change with the choice.
  const most = countTags(withTags(notes, chosen.slice(0, 1)));

  const press = (tag: string, button: HTMLButtonElement) => {
    // The first tag opens its list as a new choice, with a step back to all notes.
    if (chosen.length === 0) choose([tag]);
    else toggle(tag);
    // A tag that is gone would take the focus with it.
    if (!button.isConnected) focusHeading();
  };

  return (
    <div
      // A choice made anew starts at the start of the row.
      key={`${made} ${chosen[0]}`}
      ref={row}
      role="group"
      aria-label="Narrow by tag"
      onScroll={measure}
      // The fade says that there is more to the side.
      data-more={more || undefined}
      className="flex scroll-px-10 gap-1.5 overflow-x-auto px-3 py-1 [scrollbar-width:none] data-more:[mask-image:linear-gradient(to_right,black_calc(100%-3rem),transparent)]"
    >
      {order.map((tag) => {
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
