import { createContext, useContext, useEffect, useEffectEvent, useId, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Link, useLocation, useNavigationType } from "react-router";
import { getNotes, HttpError, type FoundNote } from "../api";
import { wordsPattern, type Passage } from "../find";
import { moveFocus } from "../focus";
import { isTouch } from "../hooks/use-desktop";
import type { Handover, LinkState } from "../hooks/use-handover";
import { useSheetRoom } from "../hooks/use-seen-top";
import { isMac, useShortcut } from "../hooks/use-shortcut";
import { untagged } from "../lists";
import { useRoot } from "../loaders";
import { formatDay } from "../time";
import { ArchivedMark } from "./archived";
import { cross, Icon, search } from "./icon";
import { countNotes, countTags } from "./tag-filter";
import { Button } from "./ui/button";
import { searchListClass, searchPanelClass, showSearchPanel } from "./ui/dialog";
import { headerIconClass, IconButton } from "./ui/icon-button";

export const OpenSearch = createContext(() => {});

/** What the server answered, and to which question: until the answer to the current one comes, the last one stays on screen. */
type Answer = { to: string; notes: FoundNote[]; error?: string };

/** A search as the person left it for a note. */
type Session = { text: string; chosen: string[]; answer: Answer | null; active: number; scroll: number };

/** The searches to come back to by a step back, by the key of the page that each was over. A reload forgets them. */
const kept = new Map<string, Session>();

/** Whether a step back to that page opens the search again. */
export const isSearchKept = (page?: string) => page !== undefined && kept.has(page);

/** The search and, for the panel inside, the way to open it. It starts empty, and goes on after a step back from a note it found. */
export function SearchProvider({ children }: { children: React.ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const { key } = useLocation();
  const stepped = useNavigationType() === "POP";
  const [open, setOpen] = useState(false);
  const [{ count, session }, setOpening] = useState<{ count: number; session?: Session }>({ count: 0 });

  const start = (session?: Session) => {
    setOpen(true);
    setOpening({ count: count + 1, session });
  };

  // At once, as iOS shows the keyboard only for a focus given while the press is handled.
  const show = () => flushSync(() => start());

  const goOn = useEffectEvent(() => {
    const session = stepped && kept.get(key);
    if (!session) return;

    kept.delete(key);
    start(session);
  });
  useEffect(() => goOn(), [key]);

  useShortcut("k", () => (dialog.current?.open ? dialog.current.close() : show()));

  return (
    <OpenSearch value={show}>
      {children}
      <dialog
        ref={dialog}
        aria-label="Search"
        onClose={() => setOpen(false)}
        // A click on the backdrop lands on the dialog itself.
        onClick={(event) => event.target === event.currentTarget && event.currentTarget.close()}
        className={searchPanelClass}
      >
        {count > 0 && <Panel key={count} dialog={dialog} open={open} session={session} />}
      </dialog>
    </OpenSearch>
  );
}

/** Opens the search from a page header, where the panel with its own button is hidden. */
export function SearchButton() {
  const openSearch = useContext(OpenSearch);

  return (
    <IconButton
      label="Search"
      shortcut={isMac ? "⌘K" : "Ctrl+K"}
      aria-keyshortcuts={isMac ? "Meta+K" : "Control+K"}
      onClick={(event) => {
        // Safari does not focus a button by a press, and the search gives the focus back to what has it.
        moveFocus(event.currentTarget);
        openSearch();
      }}
      className={headerIconClass}
    >
      <Icon d={search} />
    </IconButton>
  );
}

/** With nothing asked the panel offers the tags and the latest notes. */
function Panel({ dialog, open, session }: { dialog: React.RefObject<HTMLDialogElement | null>; open: boolean; session?: Session }) {
  const { notes, all } = useRoot();
  const { key: page } = useLocation();
  const id = useId();
  const [text, setText] = useState(session?.text ?? "");
  const [chosen, setChosen] = useState<string[]>(session?.chosen ?? []);
  const [answer, setAnswer] = useState<Answer | null>(session?.answer ?? null);
  const [active, setActive] = useState(session?.active ?? 0);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  // Then the row chosen is scrolled to and, on a tablet with keys, opened by Enter.
  const byArrows = useRef(false);
  useSheetRoom();

  const q = text.trim();
  const asked = q !== "" || chosen.length > 0;
  const tags = chosen.join(",");
  const question = JSON.stringify([q, tags]);
  /** What is on screen is not what is asked for. */
  const waiting = asked && answer?.to !== question;

  const show = useEffectEvent(() => {
    // Who comes back reads on, without the keyboard.
    const reading = !!session && isTouch();
    showSearchPanel(dialog.current!, list.current!, reading ? null : input.current);
    list.current!.scrollTop = session?.scroll ?? 0;
  });
  useLayoutEffect(() => show(), []);

  const take = useEffectEvent((next: Answer) => {
    if (answer?.to !== next.to) {
      setActive(0);
      list.current!.scrollTop = 0;
    }
    setAnswer(next);
  });

  useEffect(() => {
    if (!open || !asked) return;

    const controller = new AbortController();
    // The answer comes after the typing pauses.
    const timer = setTimeout(async () => {
      try {
        const found = await getNotes({ q, tags }, controller.signal);
        take({ to: question, notes: found });
      } catch (error) {
        if (controller.signal.aborted) return;
        take({ to: question, notes: [], error: error instanceof HttpError ? error.message : "Cannot reach the server." });
      }
    }, 150);

    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [open, asked, q, tags, question]);

  useEffect(() => {
    if (byArrows.current) list.current!.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" });
  }, [active]);

  const found = asked ? (answer?.notes ?? []) : notes;
  const shown: FoundNote[] = asked ? found : notes.slice(0, 8);
  // Only tags that the notes found have, so one more tag never leads to nothing. The most used come first.
  const uses = countTags(found);
  const offered = [...uses.keys()].filter((tag) => tag !== untagged && !chosen.includes(tag)).sort((a, b) => uses.get(b)! - uses.get(a)! || a.localeCompare(b));

  const ask = (text: string, chosen: string[]) => {
    setText(text);
    setChosen(chosen);
    setActive(0);
    byArrows.current = false;
    list.current!.scrollTop = 0;
  };

  /** Asks by a button, which can go with that. On touch the keyboard stays as it is, open or closed. */
  const askAgain = (text: string, chosen: string[]) => {
    ask(text, chosen);
    if (!isTouch()) input.current!.focus();
  };

  const onKeyDown = (event: React.KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;

    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      byArrows.current = true;
      const step = event.key === "ArrowDown" ? 1 : -1;
      setActive(Math.max(0, Math.min(shown.length - 1, active + step)));
    } else if (event.key === "Enter") {
      event.preventDefault();
      // The keyboard goes, to show what was found.
      if (isTouch() && !byArrows.current) input.current!.blur();
      else list.current!.querySelector<HTMLElement>("[aria-selected=true]")?.click();
    } else if (event.key === "Backspace" && text === "" && chosen.length > 0) {
      askAgain(text, chosen.slice(0, -1));
    }
  };

  const onOpen = (event: React.MouseEvent) => {
    // Pressed before the answer came: the note on screen is not the one asked for.
    if (waiting) return event.preventDefault();

    // Not for a new tab or window, which leaves this page where it is.
    if (!event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) {
      kept.set(page, { text, chosen, answer, active, scroll: list.current!.scrollTop });
    }
    dialog.current!.close();
  };

  const words = q.split(/\s+/);
  const nothing = asked && !waiting && !answer?.error && found.length === 0;
  const fewer = nothing
    ? [
        ...chosen.map((tag) => ({ without: `#${tag}`, ask: () => askAgain(text, chosen.filter((t) => t !== tag)) })),
        // A long text is easier to change in the field.
        ...(words.length > 1 && words.length < 7 ? words.map((word, place) => ({ without: word, ask: () => askAgain(words.toSpliced(place, 1).join(" "), chosen) })) : []),
      ]
    : [];

  return (
    <>
      <div className="flex flex-none flex-wrap items-center gap-2 border-b border-border py-2 pr-2 pl-4 md:pr-4">
        <span className="text-faint">
          <Icon d={search} className="size-5 pointer-fine:size-4" />
        </span>
        {chosen.map((tag) => (
          <button
            key={tag}
            type="button"
            aria-label={`Remove the tag ${tag}`}
            onMouseDown={keepFocus}
            onClick={() => askAgain(text, chosen.filter((t) => t !== tag))}
            className="flex h-11 max-w-full cursor-pointer items-center gap-1 rounded-md bg-text px-2 text-sm text-bg pointer-fine:h-7 pointer-fine:text-xs"
          >
            <span className="truncate">{tag}</span>
            <Icon d={cross} className="size-3" />
          </button>
        ))}
        <input
          ref={input}
          type="text"
          inputMode="search"
          enterKeyHint={isTouch() ? "search" : "go"}
          role="combobox"
          aria-label="Search notes"
          aria-expanded={shown.length > 0}
          aria-controls={`${id}-list`}
          aria-activedescendant={shown[active] && `${id}-${shown[active].id}`}
          autoComplete="off"
          autoCorrect="off"
          autoCapitalize="off"
          spellCheck={false}
          // A longer text that is pasted is cut: its start finds the note.
          maxLength={500}
          placeholder="Search notes"
          value={text}
          onChange={(event) => ask(event.target.value, chosen)}
          onKeyDown={onKeyDown}
          className="h-11 min-w-32 flex-1 text-base outline-none placeholder:text-faint pointer-fine:h-8 pointer-fine:text-sm"
        />
        <span className="md:hidden">
          <Button variant="ghost" onClick={() => dialog.current!.close()}>
            Cancel
          </Button>
        </span>
      </div>

      {offered.length > 0 && (
        <div role="group" aria-label="Tags" className="flex flex-none gap-1.5 overflow-x-auto px-4 pt-3 pb-1 [scrollbar-width:none]">
          {offered.map((tag) => (
            <button key={tag} type="button" onMouseDown={keepFocus} onClick={() => askAgain(text, [...chosen, tag])} className={`${chip} max-w-48 truncate`}>
              {tag}
            </button>
          ))}
        </div>
      )}

      <div ref={list} tabIndex={-1} className={searchListClass}>
        <p role="status" className="px-3 pt-1 pb-1 text-xs font-medium text-faint">
          {asked ? answer && (answer.error ?? (found.length === 0 ? "Nothing found" : countNotes(found.length))) : notes.length > 0 ? "Recent" : all.length > 0 ? "All notes are archived" : "No notes yet"}
        </p>
        {fewer.length > 0 && (
          <div role="group" aria-label="Search again" className="flex flex-wrap gap-1.5 px-3 py-1">
            {fewer.map(({ without, ask }, place) => (
              <button key={place} type="button" onMouseDown={keepFocus} onClick={ask} className={`${chip} max-w-full truncate`}>
                Without {without}
              </button>
            ))}
          </div>
        )}
        <div role="listbox" id={`${id}-list`} aria-label="Notes">
          {shown.map((note, index) => (
            <Link
              key={note.id}
              id={`${id}-${note.id}`}
              to={`/notes/${note.id}`}
              state={{ search: page, found: passageOf(note) } satisfies LinkState & Handover}
              // A note found from itself is a step too, to come back from. The page of the note goes to the passage itself.
              replace={false}
              preventScrollReset={!!passageOf(note)}
              role="option"
              aria-selected={index === active}
              tabIndex={-1}
              onClick={onOpen}
              onPointerMove={() => setActive(index)}
              className="flex min-h-12 flex-col justify-center gap-0.5 rounded-md px-3 py-2 text-base aria-selected:bg-selected pointer-fine:min-h-9 pointer-fine:text-sm"
            >
              <span className="flex items-baseline gap-3">
                <span className="line-clamp-2 min-w-0 flex-1 wrap-anywhere">
                  <Marked text={note.title} words={note.matched} />
                </span>
                {note.archived && <ArchivedMark />}
                <time dateTime={note.updatedAt} className="flex-none text-xs text-faint">
                  {formatDay(note.updatedAt)}
                </time>
              </span>
              {note.excerpt && (
                <span className="line-clamp-2 text-sm wrap-anywhere text-muted pointer-fine:text-xs">
                  <Marked text={note.excerpt} words={note.matched} />
                </span>
              )}
            </Link>
          ))}
        </div>
      </div>
    </>
  );
}

const chip =
  "h-11 flex-none cursor-pointer rounded-md bg-selected px-3 text-sm -outline-offset-2! hover:bg-border pointer-fine:h-7 pointer-fine:px-2.5 pointer-fine:text-xs";

/** The field keeps the focus, and a phone its keyboard. */
const keepFocus = (event: React.MouseEvent) => event.preventDefault();

const passageOf = ({ excerpt, matched }: FoundNote): Passage | undefined => (excerpt && matched ? { excerpt, matched } : undefined);

/** The text with the words marked. */
function Marked({ text, words = [] }: { text: string; words?: string[] }) {
  if (words.length === 0) return text;

  const parts: React.ReactNode[] = [];
  let end = 0;
  for (const { 0: word, index } of text.matchAll(wordsPattern(words))) {
    parts.push(
      text.slice(end, index),
      <mark key={index} className="rounded-xs bg-accent/35 text-text">
        {word}
      </mark>,
    );
    end = index + word.length;
  }

  return [...parts, text.slice(end)];
}
