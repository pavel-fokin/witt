import { useEffect, useEffectEvent, useRef, useState } from "react";
import { useBlocker } from "react-router";
import { createNote, getNote, HttpError, updateNote, type Note } from "../api";
import { isChanged, readDraft, removeDraft, writeDraft, type Draft } from "../drafts";
import { keepLoaded } from "../loaders";
import { markSeen } from "../seen";

/** Why the last save failed. After a conflict the person has to choose. */
export type Problem = { conflict: true } | { conflict: false; message: string };

/**
 * The text of an edit, and when it is kept. Every change goes to a draft in the browser. A revision is made only when
 * the person is done: by `save`, on a move to another page, and on a switch to another window, where an agent may be
 * about to read the note. So the history has one entry for an edit, not one for every pause in the typing.
 */
export function useSaving(note?: Note, onSaved?: (saved: Note) => void) {
  const [draft, setDraft] = useState<Draft>(() => readDraft(note) ?? { text: { content: note?.content ?? "" }, base: note });
  const [problem, setProblem] = useState<Problem | null>(null);
  const [saved, setSaved] = useState<Note>();
  // A save takes time, and the text can change meanwhile: what runs after it reads the latest from here.
  const live = useRef(draft);
  const queue = useRef<Promise<unknown>>(Promise.resolve());

  const keep = (next: Draft) => {
    live.current = next;
    setDraft(next);
    if (isChanged(next.text, next.base)) writeDraft(next);
    else removeDraft(next.base);
  };

  const change = (content: string) => {
    keep({ ...live.current, text: { content } });
    setProblem((last) => (last?.conflict ? last : null));
  };

  const send = async (overwrite: boolean): Promise<{ ok: boolean; note?: Note }> => {
    const { text, base } = live.current;
    if (!isChanged(text, base)) return { ok: true };

    if (text.content.trim() === "") {
      setProblem({ conflict: false, message: "A note cannot be empty." });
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
      if (error instanceof HttpError && error.status === 409) setProblem({ conflict: true });
      else setProblem({ conflict: false, message: error instanceof HttpError ? error.message : "Cannot reach the server. Your text is kept in this browser." });
      return { ok: false };
    }
  };

  /** Saves one at a time, so the next save knows the revision the last one made. `overwrite` saves on top of whatever the note is now. */
  const save = (overwrite = false) => {
    const result = queue.current.then(() => send(overwrite));
    queue.current = result;
    return result;
  };

  // A failed save holds the person once, to show why. They can still leave: the draft waits for them.
  const blocker = useBlocker(() => isChanged(live.current.text, live.current.base) && !problem);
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

  return { text: draft.text, id: draft.base?.id, saved, problem, change, save };
}
