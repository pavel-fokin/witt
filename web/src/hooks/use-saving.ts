import { useEffect, useEffectEvent, useRef, useState } from "react";
import { useBlocker } from "react-router";
import { createNote, deleteNote, getNote, HttpError, sayWhy, updateNote, type Note } from "../api";
import { isChanged, readDraft, removeDraft, tagLine, writeDraft, type Draft } from "../drafts";
import { keepLoaded } from "../loaders";
import { markSeen } from "../seen";

/** Why the last save failed. After a conflict, or with no text left, the person has to choose. */
export type Problem = { conflict: true } | { conflict: false; message: string; empty?: boolean };

const draftOf = (note?: Note, tags?: string[]): Draft => readDraft(note) ?? { text: { content: note?.content ?? tagLine(tags) }, base: note, tags };

/**
 * The text of an edit, and when it is kept. Every change goes to a draft in the browser. A revision is made only when
 * the person is done: by `save`, on a move to another page, and on a switch to another window, where an agent may be
 * about to read the note. So the history has one entry for an edit, not one for every pause in the typing.
 *
 * The to-dos ticked while the note is read are saved the same way, but make no draft: a draft opens the editor.
 *
 * A new note opens with `tags`, unless there is a draft of one.
 */
export function useSaving(note?: Note, onSaved?: (saved: Note) => void, tags?: string[]) {
  const [draft, setDraft] = useState(() => draftOf(note, tags));
  const [problem, setProblem] = useState<Problem | null>(null);
  const [saved, setSaved] = useState<Note>();
  // A save takes time, and the text can change meanwhile: what runs after it reads the latest from here.
  const live = useRef(draft);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const saves = useRef(0);
  const ticking = useRef(false);

  const keep = (next: Draft) => {
    live.current = next;
    setDraft(next);
    // A draft there is now is of an edit in another tab.
    if (ticking.current) return;
    if (isChanged(next)) writeDraft(next);
    else removeDraft(next.base);
  };

  /** Starts an edit from the note as it is now, or from the ticks that are not saved yet. Those are saved, and are part of the edit from here on. */
  const start = (now: Note) => {
    const unsaved = isChanged(live.current);
    ticking.current = false;
    keep(unsaved ? live.current : draftOf(now));
    if (unsaved) save();
  };

  /** Changes the text of the note that is read, as it is now or with the ticks before this one. */
  const tick = (content: string, now: Note) => {
    ticking.current = true;
    keep({ text: { content }, base: isChanged(live.current) ? live.current.base : now });
  };

  /** Forgets what could not be saved. */
  const drop = () => {
    const { base } = live.current;
    keep({ text: { content: base?.content ?? "" }, base });
    setProblem(null);
  };

  const change = (content: string) => {
    ticking.current = false;
    keep({ ...live.current, text: { content } });
    setProblem((last) => (last?.conflict ? last : null));
  };

  const send = async (overwrite: boolean, number: number): Promise<{ ok: boolean; note?: Note }> => {
    const { text, base } = live.current;
    if (!isChanged(live.current)) {
      // The problem would outlive the edit, and be told of as one of the ticks.
      setProblem(null);
      return { ok: true };
    }

    if (text.content.trim() === "") {
      setProblem({ conflict: false, message: "This note is empty. Delete it?", empty: true });
      return { ok: false };
    }

    try {
      let result: Note;

      if (!base) {
        result = await createNote({ content: text.content });
        removeDraft();
      } else {
        const { revision, hash } = overwrite ? await getNote(base.id) : base;
        result = await updateNote(base.id, { content: text.content, revision, hash });
      }

      keep({ text: live.current.text, base: { ...result, content: text.content } });
      setSaved(result);
      keepLoaded(result);
      onSaved?.(result);
      markSeen(result);
      setProblem(null);
      return { ok: true, note: result };
    } catch (error) {
      // The next save tries the same again, and tells how it went.
      if (number !== saves.current) return { ok: false };
      if (error instanceof HttpError && error.status === 409) setProblem({ conflict: true });
      else setProblem({ conflict: false, message: error instanceof HttpError ? error.message : "Cannot reach the server. Your text is kept in this browser." });
      return { ok: false };
    }
  };

  /** Saves one at a time, so the next save knows the revision the last one made. `overwrite` saves on top of whatever the note is now. */
  const save = (overwrite = false) => {
    const number = ++saves.current;
    const result = queue.current.then(() => send(overwrite, number));
    queue.current = result;
    return result;
  };

  /** Moves the note to the trash as it was last saved, and gives whether it is there. */
  const remove = async () => {
    try {
      await deleteNote(live.current.base!.id);
    } catch (error) {
      // Deleted already, as in another tab.
      if (!(error instanceof HttpError && error.status === 404)) {
        setProblem({ conflict: false, message: sayWhy(error, "Nothing was deleted."), empty: true });
        return false;
      }
    }

    drop();
    return true;
  };

  // A failed save holds the person once, to show why. They can still leave: the draft waits for them.
  const blocker = useBlocker(() => isChanged(live.current) && !problem);
  const saveAndGo = useEffectEvent(async () => {
    const { ok } = await save();
    if (ok) blocker.proceed?.();
    else blocker.reset?.();
  });

  useEffect(() => {
    if (blocker.state === "blocked") saveAndGo();
  }, [blocker.state]);

  const onBlur = useEffectEvent(() => save());
  const onHide = useEffectEvent(() => {
    // The tab may be closing, and then nothing would remove the draft of a new note: it would be made twice.
    if (document.visibilityState === "hidden" && live.current.base) save();
  });

  useEffect(() => {
    window.addEventListener("blur", onBlur);
    document.addEventListener("visibilitychange", onHide);

    return () => {
      window.removeEventListener("blur", onBlur);
      document.removeEventListener("visibilitychange", onHide);
    };
  }, []);

  return { text: draft.text, base: draft.base, tags: draft.tags, unsaved: isChanged(draft), id: draft.base?.id, saved, problem, start, tick, drop, change, save, remove };
}

export type Saving = ReturnType<typeof useSaving>;
