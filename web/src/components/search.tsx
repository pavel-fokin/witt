import { createContext, useContext, useEffect, useId, useRef, useState } from "react";
import { Link, useNavigate } from "react-router";
import { getNotes, HttpError, type NoteSummary } from "../api";
import { isMac, useShortcut } from "../hooks/use-shortcut";
import { useRoot } from "../loaders";
import { formatDay } from "../time";
import { cross, Icon, search } from "./icon";
import { Button, mobileIconButtonClass } from "./ui/button";

const OpenSearch = createContext(() => {});

/** The search panel and, for the pages inside, the way to open it. The panel stays mounted, so it keeps the last query. */
export function SearchProvider({ children }: { children: React.ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);

  const show = () => {
    setOpen(true);
    dialog.current?.showModal();
    // Typing replaces the last query.
    input.current?.select();
  };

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
        className="search-panel mx-0 mt-auto mb-0 h-[calc(100dvh-3.5rem)] max-h-none w-full max-w-none flex-col overflow-hidden rounded-t-2xl bg-panel text-text open:flex md:mx-auto md:mt-30 md:h-fit md:max-h-[calc(100dvh-10rem)] md:w-150 md:rounded-xl md:border md:border-border"
      >
        <Panel open={open} input={input} close={() => dialog.current?.close()} />
      </dialog>
    </OpenSearch>
  );
}

/** Opens the panel. Below md there is room only for the icon. */
export function SearchButton() {
  const open = useContext(OpenSearch);

  return (
    <button type="button" aria-label="Search" onClick={open} className={mobileIconButtonClass}>
      <Icon d={search} />
      <span className="hidden md:inline">Search</span>
      <kbd className="hidden font-sans text-xs text-faint md:inline">{isMac ? "⌘K" : "Ctrl K"}</kbd>
    </button>
  );
}

/** What the server answered, and to which question: until the answer to the current one comes, the last one stays on screen. */
type Answer = { to: string; notes: NoteSummary[]; error?: string };

/** With nothing asked the panel offers the tags and the latest notes. */
function Panel({ open, input, close }: { open: boolean; input: React.RefObject<HTMLInputElement | null>; close: () => void }) {
  const { notes } = useRoot();
  const navigate = useNavigate();
  const id = useId();
  const [text, setText] = useState("");
  const [chosen, setChosen] = useState<string[]>([]);
  const [answer, setAnswer] = useState<Answer | null>(null);
  const [active, setActive] = useState(0);
  const list = useRef<HTMLDivElement>(null);

  const q = text.trim();
  const asked = q !== "" || chosen.length > 0;
  const tags = chosen.join(",");
  const question = JSON.stringify([q, tags]);

  useEffect(() => {
    if (!open || !asked) return;

    const controller = new AbortController();
    // The answer comes after the typing pauses.
    const timer = setTimeout(async () => {
      try {
        const found = await getNotes({ q, tags }, controller.signal);
        setAnswer({ to: question, notes: found });
      } catch (error) {
        if (controller.signal.aborted) return;
        setAnswer({ to: question, notes: [], error: error instanceof HttpError ? error.message : "Cannot reach the server." });
      }
      setActive(0);
    }, 150);

    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [open, asked, q, tags, question]);

  useEffect(() => {
    list.current?.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" });
  }, [active]);

  const found = asked ? (answer?.notes ?? []) : notes;
  const shown = asked ? found : notes.slice(0, 8);
  // Only tags that the notes found have, so one more tag never leads to nothing.
  const offered = q === "" ? [...new Set(found.flatMap((note) => note.tags))].filter((tag) => !chosen.includes(tag)).sort((a, b) => a.localeCompare(b)) : [];

  const choose = (next: string[]) => {
    setChosen(next);
    setActive(0);
    input.current?.focus();
  };

  const onKeyDown = (event: React.KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;

    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      setActive(Math.max(0, Math.min(shown.length - 1, active + step)));
    } else if (event.key === "Enter") {
      event.preventDefault();
      // Typed faster than the answer came: the note on screen is not the one asked for.
      if (!shown[active] || (asked && answer?.to !== question)) return;
      close();
      navigate(`/notes/${shown[active].id}`);
    } else if (event.key === "Backspace" && text === "" && chosen.length > 0) {
      choose(chosen.slice(0, -1));
    }
  };

  return (
    <>
      <div className="flex flex-none flex-wrap items-center gap-2 border-b border-border py-2 pr-2 pl-4 md:pr-4">
        <span className="text-faint">
          <Icon d={search} />
        </span>
        {chosen.map((tag) => (
          <button
            key={tag}
            type="button"
            aria-label={`Remove the tag ${tag}`}
            onClick={() => choose(chosen.filter((t) => t !== tag))}
            className="flex h-11 max-w-full cursor-pointer items-center gap-1 rounded-md bg-text px-2 text-sm text-bg pointer-fine:h-7 pointer-fine:text-xs"
          >
            <span className="truncate">{tag}</span>
            <Icon d={cross} className="size-3" />
          </button>
        ))}
        <input
          // `showModal()` focuses the element with the attribute. React's `autoFocus` sets none.
          ref={(element) => {
            input.current = element;
            element?.setAttribute("autofocus", "");
          }}
          type="text"
          inputMode="search"
          enterKeyHint="go"
          role="combobox"
          aria-label="Search notes"
          aria-expanded={shown.length > 0}
          aria-controls={`${id}-list`}
          aria-activedescendant={shown[active] && `${id}-${shown[active].id}`}
          autoComplete="off"
          spellCheck={false}
          placeholder="Search notes"
          value={text}
          onChange={(event) => {
            setText(event.target.value);
            setActive(0);
          }}
          onKeyDown={onKeyDown}
          className="h-11 min-w-32 flex-1 text-base outline-none placeholder:text-faint pointer-fine:h-8 pointer-fine:text-sm"
        />
        <span className="md:hidden">
          <Button variant="ghost" onClick={close}>
            Cancel
          </Button>
        </span>
      </div>

      <div ref={list} className="scroll-list flex min-h-0 flex-col gap-3 overflow-y-auto p-2 pt-3">
        {offered.length > 0 && (
          <div role="group" aria-label="Tags" className="flex flex-wrap gap-1.5 px-2">
            {offered.map((tag) => (
              <button
                key={tag}
                type="button"
                onClick={() => choose([...chosen, tag])}
                className="h-11 max-w-full cursor-pointer truncate rounded-md bg-selected px-3 text-sm hover:bg-border pointer-fine:h-7 pointer-fine:px-2.5 pointer-fine:text-xs"
              >
                {tag}
              </button>
            ))}
          </div>
        )}
        <div>
          <p role="status" className="px-3 pb-1 text-xs font-medium text-faint">
            {asked ? answer && (answer.error ?? summary(found.length)) : notes.length > 0 ? "Recent" : "No notes yet"}
          </p>
          <div role="listbox" id={`${id}-list`} aria-label="Notes">
            {shown.map((note, index) => (
              <Link
                key={note.id}
                id={`${id}-${note.id}`}
                to={`/notes/${note.id}`}
                role="option"
                aria-selected={index === active}
                tabIndex={-1}
                onClick={close}
                onPointerMove={() => setActive(index)}
                className="flex min-h-12 items-center gap-3 rounded-md px-3 text-base aria-selected:bg-selected pointer-fine:min-h-9 pointer-fine:text-sm"
              >
                <span className="min-w-0 flex-1 truncate">{note.title}</span>
                <time dateTime={note.updatedAt} className="flex-none text-xs text-faint">
                  {formatDay(note.updatedAt)}
                </time>
              </Link>
            ))}
          </div>
        </div>
      </div>
    </>
  );
}

const summary = (count: number) => (count === 0 ? "Nothing found" : count === 1 ? "1 note" : `${count} notes`);
