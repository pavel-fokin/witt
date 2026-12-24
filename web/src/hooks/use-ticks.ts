import { useEffect, useEffectEvent, useRef } from "react";
import { useRevalidator } from "react-router";
import type { Note } from "../api";
import { tick } from "../tasks";
import type { Saving } from "./use-saving";

/** Long enough to read the next to-do and tick it too, so the history has one entry for them all. */
const saveAfter = 3000;

/**
 * The to-dos that the person ticks while they read the note. Reading has no end as an edit has, so they are saved when no
 * more come for a while, or before that by what saves an edit. Those that cannot be saved are taken back, and `onFail`
 * gets what to say.
 */
export function useTicks(note: Note, saving: Saving, onFail: (message: string) => void) {
  const revalidator = useRevalidator();
  const { problem } = saving;
  const content = saving.unsaved ? saving.text.content : note.content;
  const timer = useRef<number>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);

  const takeBack = useEffectEvent(() => {
    if (!problem) return;

    saving.drop();
    onFail(`${problem.conflict ? "The note was changed meanwhile" : "Could not save"}. Tick the last to-dos again.`);
    revalidator.revalidate();
  });
  useEffect(() => takeBack(), [problem]);

  /** For a change of a box anywhere in the text. */
  const onTick = ({ target }: React.ChangeEvent<HTMLElement>) => {
    const { checked, dataset } = target as HTMLInputElement;
    saving.tick(tick(content, Number(dataset.at), checked), note);
    clearTimeout(timer.current);
    timer.current = window.setTimeout(() => saving.save(), saveAfter);
  };

  return { content, onTick };
}
