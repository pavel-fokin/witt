import { useEffect, useEffectEvent, useId, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Link, useLoaderData, useRevalidator } from "react-router";
import type { Note as NoteData } from "../api";
import { caretAt, firstSeen, scrollToPlace, type Caret } from "../caret";
import { DeleteDialog } from "../components/delete-note";
import { Editor } from "../components/editor";
import { FindBar, findShortcut, useFind } from "../components/find-bar";
import { ellipsis, Icon } from "../components/icon";
import { Markdown } from "../components/markdown";
import { column, NewNoteLink, PageHeader } from "../components/page-header";
import { Reads } from "../components/reads";
import { holdLines, ReviewButton, ReviewPanel } from "../components/review";
import { SharingDialog } from "../components/sharing";
import { Toast, type Notice } from "../components/toast";
import { buttonClass } from "../components/ui/button";
import { Menu, MenuLine } from "../components/ui/menu";
import { IconButton, headerIconClass } from "../components/ui/icon-button";
import { copyText } from "../copy";
import { readDraft } from "../drafts";
import { findPassage, markMatches, showMatch, textToFind, type Passage } from "../find";
import { useWide } from "../hooks/use-desktop";
import { useArrival, useHandOver } from "../hooks/use-handover";
import { useReadMark } from "../hooks/use-read-mark";
import { useReview } from "../hooks/use-review";
import { useSaving, type Saving } from "../hooks/use-saving";
import { useSeenTop } from "../hooks/use-seen-top";
import { isMac } from "../hooks/use-shortcut";
import { useTicks } from "../hooks/use-ticks";
import { useRoot, type loadNote } from "../loaders";
import { linkTo } from "../note-links";
import { plainText } from "../plain-text";
import { isShared } from "../sharing";

export function Note() {
  const note = useLoaderData<Awaited<ReturnType<typeof loadNote>>>();

  // The key keeps the edit of one note out of another.
  return <NotePage key={note.id} loaded={note} />;
}

/** How a note is edited: as it reads, or its source. */
type Mode = "text" | "markdown";

function NotePage({ loaded }: { loaded: NoteData }) {
  const revalidator = useRevalidator();
  const { notes } = useRoot();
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
  const { place: left, fromHistory, found } = useArrival();
  // What a search has found is shown until the note is edited.
  const [behind, setBehind] = useState(editing ? found : undefined);
  // Where the person is in the text, kept from reading to editing and back. An edit without one starts at the end.
  const [place, setPlace] = useState(left);
  const actionsButton = useRef<HTMLButtonElement>(null);
  // These two are here, above reading and editing, which are one opening. An edit goes on from ticks that are being saved.
  const saving = useSaving(note, (saved) => {
    setNote(saved);
    // A poll that left before the save would bring the note without the ticks back.
    if (!editing) revalidator.revalidate();
  });
  // An edit shows the text that it started from, not one that has come since.
  const shown = (editing && saving.base) || note;
  const unread = notes.some(({ id, revision, hash, unread }) => unread && id === note.id && revision === shown.revision && hash === shown.hash);
  useReadMark(note.id, shown, note.id, unread);

  // The history was opened from this button.
  const returnFocus = useEffectEvent(() => fromHistory && actionsButton.current?.focus({ preventScroll: true }));
  useEffect(() => void returnFocus(), []);

  const edit = (from?: Caret, how: Mode = "text") => {
    setPlace(from);
    setBehind(found);
    saving.start(note);
    setEditing(how);
  };

  if (!editing) return <Reading note={note} saving={saving} place={place} found={found === behind ? undefined : found} onEdit={edit} actionsButton={actionsButton} />;

  return (
    <Editor
      note={note}
      saving={saving}
      caret={place}
      markdown={editing === "markdown"}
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
  saving: Saving;
  place?: Caret;
  /** What the search that led here has found. */
  found?: Passage;
  onEdit: (caret?: Caret, how?: Mode) => void;
  actionsButton: React.RefObject<HTMLButtonElement | null>;
};

/** A double click or double tap on the text starts editing at that place. `place` is where the last edit ended, or where the history was left. */
function Reading({ note, saving, place, found, onEdit, actionsButton }: ReadingProps) {
  const wide = useWide();
  const handOver = useHandOver();
  const article = useRef<HTMLElement>(null);
  // The text and all the room under it, where a double click edits too.
  const sheet = useRef<HTMLDivElement>(null);
  const actionsId = useId();
  const deleteDialog = useRef<HTMLDialogElement>(null);
  const sharingDialog = useRef<HTMLDialogElement>(null);
  const [sharingOpen, setSharingOpen] = useState(false);
  const { sharing } = useRoot();
  const copyAttempt = useRef(0);
  const [notice, setNotice] = useState<Notice>();
  const notices = useRef(0);

  const notify = (message: string, failed: boolean) => setNotice({ attempt: ++notices.current, message, failed });

  const copy = async (what: "Text" | "Markdown" | "Link" | "Note ID", text: string) => {
    const attempt = ++copyAttempt.current;
    const copied = await copyText(text);
    if (attempt === copyAttempt.current) notify(copied ? `${what} copied` : "Copy failed", !copied);
  };

  const { content, onTick } = useTicks(note, saving, notify);

  // Before the paint, so the text stays where it was.
  const returnToPlace = useEffectEvent(() => place && scrollToPlace(article.current!, place));
  useLayoutEffect(() => void returnToPlace(), []);

  const [toFind, setToFind] = useState("");
  // The marks stay until the person finds something else or leaves the text.
  useLayoutEffect(() => {
    if (!found) return;

    const words = findPassage(article.current!, found);
    setToFind(textToFind(words));
    markMatches(words, -1);
    window.scrollTo(0, 0);
    if (words.length > 0) showMatch(words[0]);
    return () => markMatches([]);
  }, [found]);

  // This is also where the note becomes seen, as what counts as a change depends on what was seen before.
  // Puts the lines on screen back after more changes have come into the review.
  const held = useRef<() => void>(undefined);
  const review = useReview(note, {
    onReplace: () => (held.current = holdLines(article.current!)),
    // The counter and the panel go, and the focus must not go with them.
    onGone: () => {
      if (document.activeElement === counter.current || document.activeElement?.closest(".review-panel")) (find.input.current ?? actionsButton.current)?.focus({ preventScroll: true });
    },
  });
  const panelId = useId();
  const counter = useRef<HTMLButtonElement>(null);
  // The line the person was looking at, when the review opens or closes.
  const anchor = useRef<Caret>(undefined);
  const shown = review.open ? review.data : undefined;
  const reviewing = !!shown;

  const toggleReview = () => {
    anchor.current = firstSeen(article.current);
    if (reviewing) review.close();
    else {
      // The review shows the note as it is saved.
      saving.save();
      review.start();
    }
  };

  const closeReview = () => {
    toggleReview();
    // With the find bar open there is no counter.
    (find.input.current ?? counter.current)?.focus({ preventScroll: true });
  };

  // Before the paint, so the line stays where it was as old text comes and goes.
  const keepLine = useEffectEvent(() => {
    if (anchor.current) scrollToPlace(article.current!, anchor.current);
    anchor.current = undefined;
  });
  useLayoutEffect(() => void keepLine(), [reviewing]);

  useLayoutEffect(() => {
    held.current?.();
    held.current = undefined;
  }, [review.data]);

  const find = useFind();
  useSeenTop(find.finding);

  const closeFind = () => {
    find.close();
    actionsButton.current!.focus({ preventScroll: true });
  };

  /** The first line on screen, to go on from there. */
  const leaveText = () => {
    // On a phone the menu covers the line.
    document.getElementById(actionsId)?.hidePopover();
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
    const busy = (event.target as Element).closest?.("input:not([type=checkbox]), [role=search]") || document.querySelector("dialog[open]");
    if (event.code !== "KeyE" || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || event.repeat || busy) return;

    event.preventDefault();
    editHere();
  });

  useEffect(() => {
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  /** Following a link is not an edit. Neither is a press on the old text of a review, which is not there to edit. */
  const startsEdit = (event: React.MouseEvent) => !(event.target as Element).closest("a, [role=link], button, input, [data-old], [popover]");

  const tap = useRef<{ time: number; x: number; y: number }>(undefined);
  const pointer = useRef({ touch: false, closedMenu: false, x: 0, y: 0 });
  const startedOnText = useRef(false);

  // The first click of a double click can press something over the text that goes away, such as a menu, and only the second lands on the text.
  useEffect(() => {
    const onFirstClick = (event: MouseEvent) => {
      const onText = sheet.current!.contains(event.target as Element);
      // Two taps on the text with one elsewhere between them do not edit it.
      if (!onText) tap.current = undefined;
      if (event.detail === 1) startedOnText.current = onText && !pointer.current.closedMenu;
    };
    document.addEventListener("click", onFirstClick, true);
    return () => document.removeEventListener("click", onFirstClick, true);
  }, []);

  /** A press on old text does nothing, also inside a link that the text still has. */
  const stopOnOld = (event: React.MouseEvent) => {
    if (!(event.target as Element).closest("[data-old]")) return;

    tap.current = undefined;
    event.preventDefault();
    event.stopPropagation();
  };

  /** A press that only closes an open menu never counts toward editing. */
  const onPointerDown = (event: React.PointerEvent) => {
    if (!event.isPrimary || (event.pointerType === "mouse" && event.button !== 0)) return;

    const touch = event.pointerType !== "mouse";
    const closedMenu = document.querySelector("[popover=auto]:popover-open") !== null;
    pointer.current = {
      touch,
      closedMenu,
      x: event.clientX,
      y: event.clientY,
    };
    if (!touch || closedMenu) tap.current = undefined;
  };

  const dragged = (event: React.MouseEvent) => Math.hypot(event.clientX - pointer.current.x, event.clientY - pointer.current.y) > 8;

  const editAt = (event: React.MouseEvent) => onEdit(caretAt(article.current!, event.clientX, event.clientY));

  /** Touch browsers with touch-action: manipulation do not reliably fire dblclick, so two close taps are matched here. */
  const onClick = (event: React.MouseEvent) => {
    const { touch, closedMenu } = pointer.current;

    const last = tap.current;
    tap.current = undefined;
    if (!touch || closedMenu || dragged(event) || !startsEdit(event)) return;

    if (last && event.timeStamp - last.time <= 400 && Math.hypot(event.pageX - last.x, event.pageY - last.y) <= 30) {
      editAt(event);
      return;
    }

    // Selecting text on a phone is not an edit either: it has its own menu to copy it.
    if (getSelection()?.isCollapsed) tap.current = { time: event.timeStamp, x: event.pageX, y: event.pageY };
  };

  const onDoubleClick = (event: React.MouseEvent) => {
    if (pointer.current.touch || !startedOnText.current || dragged(event) || !startsEdit(event)) return;

    editAt(event);
  };

  return (
    <>
      <PageHeader
        title={note.title}
        fade={!reviewing}
        find={find.finding && <FindBar key={toFind} text={article} input={find.input} initial={toFind} onClose={closeFind} />}
        actions={
          <>
            {review.data && review.data.places.length > 0 && (
              <ReviewButton
                ref={counter}
                count={review.data.places.length}
                unread={review.unread}
                open={reviewing}
                controls={panelId}
                onClick={toggleReview}
              />
            )}
            <NewNoteLink />
            <IconButton ref={actionsButton} label="More actions" popoverTarget={actionsId} className={headerIconClass}>
              <Icon d={ellipsis} className="size-4 stroke-[2.5]" />
            </IconButton>
            <Menu id={actionsId} label="Note actions">
              <button type="button" aria-keyshortcuts="e" className={`${buttonClass("ghost")} w-full justify-start`} onClick={editHere}>
                Edit
                <kbd aria-hidden className="ml-auto hidden font-sans text-xs text-faint pointer-fine:inline">
                  E
                </kbd>
              </button>
              <button type="button" className={`${buttonClass("ghost")} w-full justify-start`} onClick={() => onEdit(leaveText(), "markdown")}>
                Edit as Markdown
              </button>
              <MenuLine />
              {/* The bar takes the place of the header, and this popover goes with it. */}
              <button type="button" aria-keyshortcuts={findShortcut && (isMac ? "Meta+F" : "Control+F")} className={`${buttonClass("ghost")} w-full justify-start`} onClick={find.open}>
                Find in note
                {findShortcut && (
                  <kbd aria-hidden className="ml-auto hidden font-sans text-xs text-faint pointer-fine:inline">
                    {findShortcut}
                  </kbd>
                )}
              </button>
              <Link to={history} onClick={openHistory} className={`${buttonClass("ghost")} w-full justify-start`}>
                History
              </Link>
              {(sharing || isShared(note)) && (
                <button
                  type="button"
                  popoverTarget={actionsId}
                  popoverTargetAction="hide"
                  className={`${buttonClass("ghost")} w-full justify-start`}
                  onClick={() => {
                    // A copy has the last ticks too.
                    saving.save();
                    flushSync(() => setSharingOpen(true));
                    sharingDialog.current!.showModal();
                  }}
                >
                  {isShared(note) ? "Sharing" : "Share"}
                </button>
              )}
              <MenuLine />
              <button
                type="button"
                popoverTarget={actionsId}
                popoverTargetAction="hide"
                className={`${buttonClass("ghost")} w-full justify-start`}
                onClick={() => copy("Text", plainText(content))}
              >
                Copy text
              </button>
              <button
                type="button"
                popoverTarget={actionsId}
                popoverTargetAction="hide"
                className={`${buttonClass("ghost")} w-full justify-start`}
                onClick={() => copy("Markdown", content)}
              >
                Copy as Markdown
              </button>
              <button
                type="button"
                popoverTarget={actionsId}
                popoverTargetAction="hide"
                className={`${buttonClass("ghost")} w-full justify-start`}
                onClick={() => copy("Link", linkTo(note))}
              >
                Copy link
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
              {/* Only its owner deletes a note. */}
              {!note.sharedBy && (
                <>
                  <MenuLine />
                  <button
                    type="button"
                    popoverTarget={actionsId}
                    popoverTargetAction="hide"
                    className={`${buttonClass("ghost")} w-full justify-start`}
                    onClick={() => {
                      // In the trash the note has the last ticks too.
                      saving.save();
                      deleteDialog.current?.showModal();
                    }}
                  >
                    Delete
                  </button>
                </>
              )}
            </Menu>
            {/* A tick still not saved would hold the page, and there is no note to save it in. */}
            <DeleteDialog id={note.id} sharedWith={note.sharedWith} onDeleted={saving.drop} ref={deleteDialog} />
            <SharingDialog note={note} open={sharingOpen} onClose={() => setSharingOpen(false)} onLeft={saving.drop} ref={sharingDialog} />
          </>
        }
      />
      <div className={`${column} flex flex-1 flex-col`}>
        <div
          ref={sheet}
          onPointerDown={onPointerDown}
          onPointerCancel={() => (tap.current = undefined)}
          onClick={onClick}
          onDoubleClick={onDoubleClick}
          onClickCapture={stopOnOld}
          onAuxClickCapture={stopOnOld}
          className="flex-1 touch-manipulation"
        >
          <article ref={article} onChange={onTick}>
            <Markdown text={shown ? shown.content : content} places={shown?.places} tickable={!shown} tagLinks />
          </article>
          <Reads note={note} />
        </div>
        {shown && <ReviewPanel id={panelId} article={article} places={shown.places} finding={find.finding} onCloseFind={closeFind} onClose={closeReview} />}
      </div>
      <Toast notice={notice} onClose={() => setNotice(undefined)} returnFocus={() => actionsButton.current?.focus({ preventScroll: true })} />
    </>
  );
}
