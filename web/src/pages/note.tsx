import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import { Link, useLoaderData, useRevalidator } from "react-router";
import type { Note as NoteData } from "../api";
import { caretAt, scrollToPlace, type Caret } from "../caret";
import { Editor } from "../components/editor";
import { Markdown } from "../components/markdown";
import { NoteMeta } from "../components/note-meta";
import { column, PageHeader } from "../components/page-header";
import { SearchButton } from "../components/search";
import { buttonClass } from "../components/ui/button";
import { readDraft } from "../drafts";
import type { loadNote } from "../loaders";
import { markSeen } from "../seen";

export function Note() {
  const note = useLoaderData<Awaited<ReturnType<typeof loadNote>>>();

  // The key keeps the edit of one note out of another.
  return <NotePage key={note.id} loaded={note} />;
}

function NotePage({ loaded }: { loaded: NoteData }) {
  const revalidator = useRevalidator();
  const [saved, setSaved] = useState(loaded);
  // Just saved, the note is newer here than in the loader.
  const note = saved.revision > loaded.revision ? saved : loaded;
  // An edit that could not be saved goes on.
  const [editing, setEditing] = useState(() => readDraft(loaded) !== null);
  // Where the person is in the text, kept from reading to editing and back. An edit without one starts at the end.
  const [place, setPlace] = useState<Caret>();

  const edit = (from?: Caret) => {
    setPlace(from);
    setEditing(true);
  };

  if (!editing) return <Reading note={note} place={place} onEdit={edit} />;

  return (
    <Editor
      note={note}
      caret={place}
      onDone={(left, result) => {
        if (result) setSaved(result);
        setPlace(left);
        setEditing(false);
        revalidator.revalidate();
      }}
    />
  );
}

/** A press on the text starts editing at that place. `place` is where the last edit ended. */
function Reading({ note, place, onEdit }: { note: NoteData; place?: Caret; onEdit: (caret?: Caret) => void }) {
  const article = useRef<HTMLElement>(null);

  // Before the paint, so the text stays where it was.
  const returnToPlace = useEffectEvent(() => place && scrollToPlace(article.current!, place));
  useLayoutEffect(() => void returnToPlace(), []);

  useEffect(() => markSeen(note), [note]);

  /** From the keyboard: at the first line on screen. */
  const editHere = () => {
    const { left, top } = article.current!.getBoundingClientRect();
    onEdit(caretAt(article.current!, left + 1, Math.max(top + 14, 80)));
  };

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    const busy = (event.target as Element).closest?.("input") || document.querySelector("dialog[open]");
    if (event.code !== "KeyE" || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || event.repeat || busy) return;

    event.preventDefault();
    editHere();
  });

  useEffect(() => {
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const onClick = (event: React.MouseEvent) => {
    // Following a link and selecting text to copy are not edits.
    if ((event.target as Element).closest("a, button, input") || !getSelection()?.isCollapsed) return;

    onEdit(caretAt(article.current!, event.clientX, event.clientY));
  };

  return (
    <>
      <PageHeader
        title={note.title}
        actions={
          <>
            {/* Seen only when focused: a press on the text needs a pointer. */}
            <button type="button" onClick={editHere} className={`${buttonClass("ghost")} not-focus:sr-only`}>
              Edit
            </button>
            <SearchButton />
            <Link to={`/notes/${note.id}/history`} className={buttonClass("ghost")}>
              History
            </Link>
          </>
        }
      />
      <div className={`${column} flex flex-1 flex-col`}>
        <NoteMeta id={note.id} tags={note.tags} time={note.updatedAt} />
        <article ref={article} onClick={onClick} className="flex-1 cursor-text">
          <Markdown text={note.content} />
        </article>
      </div>
    </>
  );
}
