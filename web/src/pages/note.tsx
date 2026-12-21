import { useEffect, useEffectEvent, useId, useLayoutEffect, useRef, useState } from "react";
import { Link, useLoaderData, useRevalidator } from "react-router";
import type { Note as NoteData } from "../api";
import { caretAt, firstSeen, scrollToPlace, selectedIn, type Caret } from "../caret";
import { DeleteDialog } from "../components/delete-note";
import { CopyToast, type CopyResult } from "../components/copy-toast";
import { Editor } from "../components/editor";
import { FindBar, findShortcut, useFind } from "../components/find-bar";
import { ellipsis, Icon } from "../components/icon";
import { Markdown } from "../components/markdown";
import { Markers } from "../components/markers";
import { column, PageHeader } from "../components/page-header";
import { SearchButton } from "../components/search";
import { buttonClass } from "../components/ui/button";
import { menuClass } from "../components/ui/menu";
import { ToolbarButton } from "../components/ui/toolbar-button";
import { copyText } from "../copy";
import { readDraft } from "../drafts";
import { useWide } from "../hooks/use-desktop";
import { useChangeHistory } from "../hooks/use-change-history";
import { useArrival, useHandOver } from "../hooks/use-handover";
import { useSeenTop } from "../hooks/use-seen-top";
import { isMac } from "../hooks/use-shortcut";
import { useRoot, type loadNote } from "../loaders";

export function Note() {
  const note = useLoaderData<Awaited<ReturnType<typeof loadNote>>>();

  // The key keeps the edit of one note out of another.
  return <NotePage key={note.id} loaded={note} />;
}

/** How a note is edited: as it reads, or its source. */
type Mode = "text" | "markdown";

function NotePage({ loaded }: { loaded: NoteData }) {
  const revalidator = useRevalidator();
  // The last to come, from a save or from the loader, is the newest. The revision does not tell: a sync that resolves a
  // conflict can make it lower.
  const [note, setNote] = useState(loaded);
  const [last, setLast] = useState(loaded);
  if (last !== loaded) {
    setLast(loaded);
    setNote(loaded);
  }
  // An edit that could not be saved goes on.
  const [editing, setEditing] = useState<Mode | false>(() => readDraft(loaded) !== null && "text");
  const { place: left, fromHistory } = useArrival();
  // Where the person is in the text, kept from reading to editing and back. An edit without one starts at the end.
  const [place, setPlace] = useState(left);
  const actionsButton = useRef<HTMLButtonElement>(null);

  // The history was opened from this button.
  const returnFocus = useEffectEvent(() => fromHistory && actionsButton.current?.focus({ preventScroll: true }));
  useEffect(() => void returnFocus(), []);

  const edit = (from?: Caret, how: Mode = "text") => {
    setPlace(from);
    setEditing(how);
  };

  if (!editing) return <Reading note={note} place={place} onEdit={edit} actionsButton={actionsButton} />;

  return (
    <Editor
      note={note}
      caret={place}
      markdown={editing === "markdown"}
      onSaved={setNote}
      onDone={(left) => {
        setPlace(left);
        setEditing(false);
        revalidator.revalidate();
      }}
    />
  );
}

type ReadingProps = {
  note: NoteData;
  place?: Caret;
  onEdit: (caret?: Caret, how?: Mode) => void;
  actionsButton: React.RefObject<HTMLButtonElement | null>;
};

/** A press on the text starts editing at that place, and so does selecting a part of it with a mouse. `place` is where the last edit ended, or where the history was left. */
function Reading({ note, place, onEdit, actionsButton }: ReadingProps) {
  const wide = useWide();
  const { trash } = useRoot();
  const handOver = useHandOver();
  const article = useRef<HTMLElement>(null);
  const actionsId = useId();
  const deleteDialog = useRef<HTMLDialogElement>(null);
  const pressClosedCard = useRef(false);
  const copyAttempt = useRef(0);
  const [copyResult, setCopyResult] = useState<CopyResult>();

  const copy = async (what: CopyResult["what"], text: string) => {
    const attempt = ++copyAttempt.current;
    const copied = await copyText(text);
    if (attempt === copyAttempt.current) setCopyResult({ attempt, what, copied });
  };

  // Before the paint, so the text stays where it was.
  const returnToPlace = useEffectEvent(() => place && scrollToPlace(article.current!, place));
  useLayoutEffect(() => void returnToPlace(), []);

  // This is also where the note becomes seen, as what the markers show depends on what was seen before.
  const changes = useChangeHistory(note);

  const find = useFind();
  useSeenTop(find.finding);

  const closeFind = () => {
    find.close();
    actionsButton.current!.focus({ preventScroll: true });
  };

  /** The first line on screen, to go on from there. An open card can lie over it. */
  const leaveText = () => {
    document.querySelector<HTMLElement>(".change-card:popover-open")?.hidePopover();
    return firstSeen(article.current);
  };

  const editHere = () => onEdit(leaveText());

  const history = `/notes/${note.id}/revisions`;

  /** From lg up the history opens beside the text. A click for a new tab or window is left to the browser. */
  const openHistory = (event: React.MouseEvent) => {
    if (!wide || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;

    event.preventDefault();
    handOver(history, { place: leaveText() });
  };

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    const busy = (event.target as Element).closest?.("input, [role=search]") || document.querySelector("dialog[open]");
    if (event.code !== "KeyE" || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || event.repeat || busy) return;

    event.preventDefault();
    editHere();
  });

  useEffect(() => {
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  /** Following a link is not an edit. Neither is a press that closed a card. */
  const startsEdit = ({ target }: { target: EventTarget | null }) => !pressClosedCard.current && !(target as Element).closest?.("a, button, input");

  const onClick = (event: React.MouseEvent) => {
    // Selecting text on a phone is not an edit either: it has its own menu to copy it.
    if (!startsEdit(event) || !getSelection()?.isCollapsed) return;

    onEdit(caretAt(article.current!, event.clientX, event.clientY));
  };

  /** The click that ends a selection can land outside the text, so it is caught on the whole page. */
  const onMouseDown = () => {
    if (!matchMedia("(pointer: fine)").matches) return;

    const onSelected = (event: MouseEvent) => {
      const selected = article.current && selectedIn(article.current);
      if (selected && startsEdit(event)) onEdit(selected);
    };
    document.addEventListener("click", onSelected, { once: true });
  };

  return (
    <>
      <PageHeader
        title={note.title}
        find={find.finding && <FindBar text={article} input={find.input} onClose={closeFind} />}
        actions={
          <>
            {/* Seen only when focused: a press on the text needs a pointer. */}
            <button type="button" onClick={editHere} className={`${buttonClass("ghost")} not-focus:sr-only`}>
              Edit
            </button>
            <SearchButton />
            <ToolbarButton ref={actionsButton} label="More actions" popoverTarget={actionsId}>
              <Icon d={ellipsis} className="size-4 stroke-[2.5]" />
            </ToolbarButton>
            <div
              id={actionsId}
              popover="auto"
              role="group"
              aria-label="Note actions"
              className={menuClass}
            >
              {/* The bar takes the place of the header, and this popover goes with it. */}
              <button type="button" aria-keyshortcuts={findShortcut && (isMac ? "Meta+F" : "Control+F")} className={`${buttonClass("ghost")} w-full justify-start`} onClick={find.open}>
                Find in note
                {findShortcut && (
                  <kbd aria-hidden className="ml-auto hidden font-sans text-xs text-faint pointer-fine:inline">
                    {findShortcut}
                  </kbd>
                )}
              </button>
              <button type="button" className={`${buttonClass("ghost")} w-full justify-start`} onClick={() => onEdit(leaveText(), "markdown")}>
                Edit as Markdown
              </button>
              <button
                type="button"
                popoverTarget={actionsId}
                popoverTargetAction="hide"
                className={`${buttonClass("ghost")} w-full justify-start`}
                onClick={() => copy("Note", note.content)}
              >
                Copy text
              </button>
              {/* People paste ids to agents. */}
              <button
                type="button"
                popoverTarget={actionsId}
                popoverTargetAction="hide"
                className={`${buttonClass("ghost")} w-full justify-start`}
                onClick={() => copy("Note ID", note.id)}
              >
                Copy note ID
              </button>
              <Link to={history} onClick={openHistory} className={`${buttonClass("ghost")} w-full justify-start`}>
                History
              </Link>
              {trash && (
                <button
                  type="button"
                  popoverTarget={actionsId}
                  popoverTargetAction="hide"
                  className={`${buttonClass("ghost")} w-full justify-start`}
                  onClick={() => deleteDialog.current?.showModal()}
                >
                  Delete
                </button>
              )}
            </div>
            {trash && <DeleteDialog id={note.id} ref={deleteDialog} />}
          </>
        }
      />
      <div className={`${column} flex flex-1 flex-col`}>
        {/* Isolated, so what lies behind the text is still over the page. */}
        <div className="relative isolate flex flex-1 flex-col">
          <article ref={article} onMouseDown={onMouseDown} onClick={onClick} className="flex-1 cursor-text">
            <Markdown text={note.content} history={changes} />
          </article>
          {changes && <Markers key={changes.key} article={article} blocked={pressClosedCard} />}
        </div>
      </div>
      <CopyToast result={copyResult} onClose={() => setCopyResult(undefined)} returnFocus={actionsButton} />
    </>
  );
}
