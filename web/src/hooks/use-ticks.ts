import { useEffect, useEffectEvent, useRef } from "react";
import { useRevalidator } from "react-router";
import type { Note } from "../api";
import { tick } from "../tasks";
import type { Saving } from "./use-saving";

/** Long enough to read the next to-do and tick it too, so the history has one entry for them all. */
const saveAfter = 3000;

/** How long until the next try, when the server could not be reached. */
const retryAfter = 5000;

/**
 * The to-dos that the person ticks while they read the note. Reading has no end as an edit has, so they are saved when no
 * more come for a while, or before that by what saves an edit. Without the server they stay as they are, and are saved
 * once it is back, as long as the note is open, with a last try when the person leaves it. Those that cannot be saved are taken back. `notify` gets what to say.
 */
export function useTicks(note: Note, saving: Saving, notify: (message: string, failed: boolean) => void) {
  const revalidator = useRevalidator();
  const { problem, saved } = saving;
  const content = saving.unsaved ? saving.text.content : note.content;
  const timer = useRef<number>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);

  // Set once the person was told that the ticks wait for the server, with what was saved last by then.
  const waiting = useRef<{ saved?: Note }>(null);
  const retry = useEffectEvent(() => saving.save());
  const onLeave = useEffectEvent(() => void (waiting.current && saving.save()));
  useEffect(() => () => onLeave(), []);

  /** Each save that fails gives a new problem, so this is run after each. */
  const onProblem = useEffectEvent(() => {
    if (problem && !problem.conflict && problem.unavailable) {
      if (!waiting.current) notify("Cannot reach the server. Keep this note open, and the ticks are saved when it is back.", true);
      waiting.current ??= { saved };
      return true;
    }

    if (problem) {
      saving.drop();
      notify(`${problem.conflict ? "The note was changed meanwhile" : "Could not save"}. Tick the last to-dos again.`, true);
      revalidator.revalidate();
    } else if (waiting.current && waiting.current.saved !== saved) notify("Ticks saved", false);
    waiting.current = null;
  });

  useEffect(() => {
    if (!onProblem()) return;

    const next = setTimeout(retry, retryAfter);
    window.addEventListener("online", retry);
    return () => {
      clearTimeout(next);
      window.removeEventListener("online", retry);
    };
  }, [problem]);

  /** For a change of a box anywhere in the text. */
  const onTick = ({ target }: React.ChangeEvent<HTMLElement>) => {
    const { checked, dataset } = target as HTMLInputElement;
    saving.tick(tick(content, Number(dataset.at), checked), note);
    clearTimeout(timer.current);
    timer.current = window.setTimeout(() => saving.save(), saveAfter);
  };

  return { content, onTick };
}
