import { useEffect, useRef, useState } from "react";
import { getRevision, getRevisions, type Note, type RevisionSummary } from "../api";
import type { ChangeHistory, Marked } from "../markers";
import { finishReading, startReading, whatIsNew } from "../seen";

/** The note is the same while its id, revision and hash are. The revision alone is not enough: a sync can put another text under it. */
const keyOf = ({ id, revision, hash }: Note) => `${id}:${revision}:${hash}`;

/** Each needs its text, and a comparison with it. */
const mostMarked = 50;

/** The agents' revisions that mark: all those after `after`, and the two before them, a step paler each. `found` tells that this reading found those after `after`. */
function marked(agents: RevisionSummary[], found: boolean, after = Infinity): Marked[] {
  const firstNew = agents.findIndex((revision) => revision.number > after);
  // Without a new one, the latest is the new one.
  const newest = firstNew === -1 ? agents.length - 1 : firstNew;

  return agents
    .map((revision, index) => ({ ...revision, level: Math.max(newest - index, 0), unread: found && revision.number > after }))
    .filter(({ level }) => level <= 2)
    .slice(-mostMarked) as Marked[];
}

/** Loads only the texts that the marks need: each marked revision, and the one before it. */
async function load(note: Note, list: Marked[], signal: AbortSignal): Promise<ChangeHistory | undefined> {
  if (!list.length) return;

  const numbers = new Set(list.flatMap(({ number }) => [number - 1, number]));
  numbers.delete(note.revision);
  const texts = new Map([[note.revision, note.content]]);
  await Promise.all([...numbers].map(async (number) => texts.set(number, (await getRevision(note.id, String(number), signal)).content)));

  const steps: ChangeHistory["steps"] = [];
  list.forEach((by, index) => {
    // Where the marks start, and then the person's own edits between two agents.
    if (by.number - 1 !== list[index - 1]?.number) steps.push({ text: texts.get(by.number - 1)! });
    steps.push({ text: texts.get(by.number)!, by });
  });
  // And those after the last agent.
  if (list.at(-1)!.number !== note.revision) steps.push({ text: note.content });

  return { key: keyOf(note), steps };
}

/**
 * What the agents changed in the note, for the markers, and the moment the note is read: it is marked as seen only here,
 * as what is new depends on what was seen before. It is loaded again only when the note itself changes, not on every poll.
 * Without it, because it could not be loaded, the note is shown without markers.
 */
export function useChangeHistory(note: Note) {
  const [history, setHistory] = useState<ChangeHistory>();
  const [attempt, setAttempt] = useState(0);
  const failed = useRef(false);
  // What is new stays new until the person leaves or edits, even if more comes while they look.
  const moved = useRef(false);
  const key = keyOf(note);

  // A poll brings a new note object, and that is when a load that failed is tried again.
  useEffect(() => {
    if (failed.current) {
      failed.current = false;
      setAttempt((last) => last + 1);
    }
  }, [note]);

  useEffect(() => {
    const onHide = () => {
      if (document.visibilityState === "hidden") moved.current = false;
    };
    document.addEventListener("visibilitychange", onHide);
    return () => document.removeEventListener("visibilitychange", onHide);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    startReading(note, moved.current);

    (async () => {
      const revisions = await getRevisions(note.id, signal);
      if (signal.aborted) return;

      // The first revision is the note itself, not a change. Of those without a source nobody knows who made them.
      const agents = revisions.filter(({ number, source }) => number > 1 && number <= note.revision && (source === "cli" || source === "api")).sort((a, b) => a.number - b.number);
      const { after, moved: found } = whatIsNew(note.id, agents);

      const loaded = await load(note, marked(agents, found || moved.current, after), signal);
      if (signal.aborted) return;

      finishReading(note.id, after);
      moved.current ||= found;
      setHistory(loaded);
    })().catch(() => {
      if (signal.aborted) return;
      failed.current = true;
      setHistory(undefined);
    });

    return () => controller.abort();
    // `note` is read when its key changes, and `attempt` is the retry.
  }, [key, attempt]);

  return history?.key === key ? history : undefined;
}
