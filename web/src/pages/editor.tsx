import { useEffect, useRef, useState } from "react";
import { Link, useBlocker, useLoaderData, useLocation, useNavigate } from "react-router";
import { createNote, getNote, HttpError, updateNote, type Note } from "../api";
import { column, PageHeader } from "../components/page-header";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { useShortcut } from "../hooks/use-shortcut";
import type { loadNote } from "../loaders";

/** A new note. */
export function NewNote() {
  return <Editor />;
}

/** An existing note, as it was when the page opened. */
export function EditNote() {
  const note = useLoaderData<Awaited<ReturnType<typeof loadNote>>>();

  // The browser's history can jump from editing one note to another: the key keeps the text of one out of the other.
  return <Editor key={note.id} note={note} />;
}

const parseTags = (text: string) =>
  text
    .split(",")
    .map((tag) => tag.trim())
    .filter(Boolean);

function Editor({ note }: { note?: Note }) {
  const navigate = useNavigate();
  const { search } = useLocation();
  const [content, setContent] = useState(note?.content ?? "");
  const [tags, setTags] = useState(note?.tags.join(", ") ?? "");
  const [reason, setReason] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [conflict, setConflict] = useState(false);
  const saved = useRef(false);

  const dirty = content !== (note?.content ?? "") || parseTags(tags).join() !== (note?.tags.join() ?? "") || reason !== "";
  const canSave = content.trim() !== "" && !saving;

  // A move inside the app asks first, unless it is the one after saving or only changes the search.
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) => dirty && !saved.current && currentLocation.pathname !== nextLocation.pathname,
  );

  useEffect(() => {
    if (blocker.state !== "blocked") return;

    if (window.confirm("Leave without saving? Your changes will be lost.")) blocker.proceed();
    else blocker.reset();
  }, [blocker]);

  // Closing the tab asks too.
  useEffect(() => {
    if (!dirty) return;

    const onBeforeUnload = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", onBeforeUnload);

    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);

  /** `overwrite` saves on top of whatever the note is now, after a conflict. */
  const save = async (overwrite = false) => {
    if (!canSave) return;

    setSaving(true);
    setError(null);
    setConflict(false);

    try {
      const input = { content, tags: parseTags(tags), reason: reason.trim() };
      let result: Note;

      if (!note) result = await createNote(input);
      else {
        // The revision the page opened with: the server refuses the save if the note has moved on since.
        const revision = overwrite ? (await getNote(note.id)).revision : note.revision;
        result = await updateNote(note.id, { ...input, revision });
      }

      // Still saving until the next page opens: another press must not save again.
      saved.current = true;
      navigate({ pathname: `/notes/${result.id}`, search });
    } catch (e) {
      if (e instanceof HttpError && e.status === 409) setConflict(true);
      else setError(e instanceof HttpError ? e.message : "Cannot reach the server. Your text is kept here.");
      setSaving(false);
    }
  };

  useShortcut("s", save);

  const back = note ? `/notes/${note.id}` : "/";

  return (
    <>
      <PageHeader
        title={note ? `Edit: ${note.title}` : "New note"}
        actions={
          <>
            <Button variant="ghost" onClick={() => navigate({ pathname: back, search })}>
              Cancel
            </Button>
            <Button type="submit" form="editor" variant="primary" disabled={!canSave}>
              Save
            </Button>
          </>
        }
      />
      <form
        id="editor"
        className={`${column} flex flex-1 flex-col gap-4`}
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
      >
        {/* Stuck under the header, so the message shows even when the text is long and scrolled. */}
        {error && (
          <p role="alert" className="sticky top-15 z-10 bg-bg py-1 text-sm text-text">
            {error}
          </p>
        )}
        {conflict && note && (
          <div role="alert" className="sticky top-15 z-10 flex flex-col items-start gap-3 rounded-md border border-border bg-surface px-4 py-3 text-sm">
            <p>
              This note was changed while you were editing. Your text is still here. Saving over it keeps the other version in
              the history, so nothing is lost.
            </p>
            <div className="flex flex-wrap items-center gap-2">
              <Link to={`/notes/${note.id}`} target="_blank" rel="noreferrer" className="inline-flex h-11 items-center underline underline-offset-4 hover:text-muted pointer-fine:h-8">
                Open the current version
              </Link>
              <Button variant="secondary" disabled={saving} onClick={() => save(true)}>
                Save over it
              </Button>
            </div>
          </div>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="flex flex-col gap-1 text-sm text-faint">
            Tags, separated by commas
            <Input value={tags} readOnly={saving} onChange={(event) => setTags(event.target.value)} />
          </label>
          <label className="flex flex-col gap-1 text-sm text-faint">
            Reason (optional)
            <Input value={reason} readOnly={saving} onChange={(event) => setReason(event.target.value)} />
          </label>
        </div>
        <textarea
          aria-label="Markdown"
          value={content}
          // What is typed after the text was sent would be lost.
          readOnly={saving}
          onChange={(event) => setContent(event.target.value)}
          spellCheck={false}
          className="min-h-[60dvh] w-full flex-1 resize-y rounded-md border border-border bg-bg p-3 font-mono text-base leading-6 field-sizing-content"
        />
      </form>
    </>
  );
}
