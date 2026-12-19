import { createContext, useContext, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import type { NoteSummary } from "../api";
import { useRoot } from "../loaders";
import { chevron, cross, Icon } from "./icon";

/** Stands among the chosen tags for "has no tags". No tag is empty. */
const untagged = "";

type FilterState = { chosen: string[]; setChosen: (tags: string[]) => void; all: boolean; setAll: (all: boolean) => void };

const Filter = createContext<FilterState>({ chosen: [], setChosen: () => {}, all: false, setAll: () => {} });

/** Keeps the chosen tags, and whether all are offered, while the person goes from note to note. A reload forgets them, so that no note looks lost the next day. */
export function FilterProvider({ children }: { children: React.ReactNode }) {
  const [chosen, setChosen] = useState<string[]>([]);
  const [all, setAll] = useState(false);

  return <Filter value={{ chosen, setChosen, all, setAll }}>{children}</Filter>;
}

/** The notes that have all the chosen tags. */
export function useFilteredNotes(): NoteSummary[] {
  const { notes } = useRoot();
  const { chosen } = useContext(Filter);

  return notes.filter((note) => chosen.every((tag) => (tag === untagged ? note.tags.length === 0 : note.tags.includes(tag))));
}

/** How many tags are offered before the person asks for all. */
const few = 6;

/** How many notes the list has, and under it, once opened, the tags to narrow the list by. Stays over the list as it scrolls. */
export function TagFilter({ found, large }: { found: NoteSummary[]; large: boolean }) {
  const { chosen, setChosen, all, setAll } = useContext(Filter);
  const [open, setOpen] = useState(readOpen);
  const top = useRef<HTMLDivElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const tagList = useRef<HTMLDivElement>(null);

  // Only tags that the notes found have, so one more tag never leads to nothing.
  const uses = countTags(found);
  const offered = [...uses.keys()]
    .filter((tag) => tag !== untagged && !chosen.includes(tag))
    .sort((a, b) => uses.get(b)! - uses.get(a)! || a.localeCompare(b));
  const offerUntagged = uses.has(untagged) && !chosen.includes(untagged);
  const row = large ? largeRow : smallRow;

  const toggleTag = (tag: string, button: HTMLButtonElement) => {
    flushSync(() => setChosen(chosen.includes(tag) ? chosen.filter((t) => t !== tag) : [...chosen, tag]));
    // A tag no longer shown would take the focus with it.
    if (!button.isConnected) toggle.current?.focus({ preventScroll: true });
  };

  const toggleOpen = () => {
    flushSync(() => setOpen(!open));
    keepOpen(!open);
    // The tags are at the start of the list, which may be scrolled far from it.
    tagList.current?.scrollIntoView();
  };

  // The chosen tags can take more than one line. The notes keep clear of them by this.
  useLayoutEffect(() => {
    top.current!.parentElement!.style.setProperty("--filter-height", `${top.current!.offsetHeight}px`);
  });

  return (
    <>
      <div ref={top} className={`sticky z-5 mb-3 bg-bg ${large ? "top-15" : "top-0"}`}>
        {/* The button takes a press anywhere in the row but on the tags, which lie over it. */}
        <div className={`${rowLook} relative flex-wrap py-1 pr-9 ${large ? "min-h-12" : "min-h-11 pointer-fine:min-h-8 pointer-fine:text-sm"}`}>
          <button
            ref={toggle}
            type="button"
            aria-expanded={open}
            onClick={toggleOpen}
            className="cursor-pointer font-medium text-text outline-none after:absolute after:inset-0 after:rounded-md focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-accent"
          >
            {/* Beside the chosen tags there is little room, and they tell what the row is about. */}
            {chosen.length > 0 && !open ? (
              countNotes(found.length)
            ) : (
              <>
                Tags <span className={count}>({countNotes(found.length)})</span>
              </>
            )}
          </button>
          {!open &&
            chosen.map((tag) => (
              <button
                key={tag}
                type="button"
                aria-label={`Remove ${nameOf(tag)}`}
                onClick={(event) => toggleTag(tag, event.currentTarget)}
                className="relative flex h-11 max-w-full min-w-0 cursor-pointer items-center gap-1 rounded-md bg-selected px-2 text-sm text-text hover:bg-border pointer-fine:h-6 pointer-fine:text-xs"
              >
                <span className="truncate">{nameOf(tag)}</span>
                <Icon d={cross} className="size-3" />
              </button>
            ))}
          <Icon d={chevron} className={`pointer-events-none absolute right-3 size-4 ${open ? "-rotate-90" : "rotate-90"}`} />
        </div>
      </div>

      <p role="status" className="sr-only">
        {countNotes(found.length)}
      </p>

      {open && (
        <div ref={tagList} role="group" aria-label="Filter by tag" className="-mt-3 mb-3 scroll-mt-[calc(var(--filter-height)+0.75rem)]">
          {/* One list, so that a tag keeps the focus as it moves up. */}
          {[...chosen, ...(all ? offered : offered.slice(0, few)), ...(offerUntagged ? [untagged] : [])].map((tag) => (
            <button key={tag} type="button" aria-pressed={chosen.includes(tag)} onClick={(event) => toggleTag(tag, event.currentTarget)} className={row}>
              <span className="min-w-0 flex-1 truncate text-left">{nameOf(tag)}</span>
              {chosen.includes(tag) && <Icon d={cross} className="size-3" />}
              <span className={count}>
                {uses.get(tag) ?? 0}
                <span className="sr-only">{uses.get(tag) === 1 ? " note" : " notes"}</span>
              </span>
            </button>
          ))}
          {offered.length > few && (
            <button type="button" aria-expanded={all} onClick={() => setAll(!all)} className={row}>
              <span className="text-faint">{all ? "Fewer tags" : `All ${offered.length} tags`}</span>
            </button>
          )}
        </div>
      )}
    </>
  );
}

/** A note without tags counts under `untagged`. */
function countTags(notes: NoteSummary[]): Map<string, number> {
  const uses = new Map<string, number>();
  for (const { tags } of notes) {
    for (const tag of tags.length > 0 ? tags : [untagged]) uses.set(tag, (uses.get(tag) ?? 0) + 1);
  }

  return uses;
}

const nameOf = (tag: string) => (tag === untagged ? "Untagged" : tag);

const countNotes = (count: number) => (count === 1 ? "1 note" : `${count} notes`);

const count = "font-normal text-faint tabular-nums";

const rowLook =
  "flex w-full items-center gap-2 rounded-md px-3 text-base text-muted hover:bg-selected/60 hover:text-text aria-pressed:bg-selected aria-pressed:font-medium aria-pressed:text-text aria-pressed:forced-colors:border aria-pressed:forced-colors:border-current";
const largeRow = `${rowLook} h-12 cursor-pointer`;
const smallRow = `${rowLook} h-11 cursor-pointer pointer-fine:h-8 pointer-fine:text-sm`;

const openKey = "tags-open";

function readOpen(): boolean {
  try {
    return localStorage.getItem(openKey) === "true";
  } catch {
    return false;
  }
}

function keepOpen(open: boolean) {
  try {
    localStorage.setItem(openKey, String(open));
  } catch {
    // Blocked or full: the tags are closed again after a reload.
  }
}
