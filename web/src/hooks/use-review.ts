import { useEffect, useEffectEvent, useRef, useState } from "react";
import { placesOf, type Place, type Step } from "../agent-changes";
import { getRevision, getRevisions, type Note, type RevisionSummary } from "../api";
import { isAnotherPerson } from "../author";
import { parse } from "../components/markdown";
import { keepReading, reading, startReading } from "../seen";

/** The note is the same while its id, revision and hash are. The revision alone is not enough: a sync can put another text under it. */
const keyOf = ({ id, revision, hash }: Note) => `${id}:${revision}:${hash}`;

/** Each needs its text, and a comparison with it. */
const mostRevisions = 50;

/** What others, agents or people, changed in one text of the note since the revision `base`. `latest` is the last revision of theirs in it. */
export type Review = { revision: number; content: string; base: number; latest: number; places: Place[] };

/** Loads only the texts that the walk needs: each revision by others, and the one before it. */
async function load(note: Note, others: RevisionSummary[], signal: AbortSignal): Promise<Place[]> {
  if (!others.length) return [];

  const numbers = new Set(others.flatMap(({ number }) => [number - 1, number]));
  numbers.delete(note.revision);
  const texts = new Map([[note.revision, note.content]]);
  await Promise.all([...numbers].map(async (number) => texts.set(number, (await getRevision(note.id, String(number), signal)).content)));

  const steps: Step[] = [];
  others.forEach((by, index) => {
    // Where the count starts, and then the person's own edits between two of others.
    if (by.number - 1 !== others[index - 1]?.number) steps.push({ text: texts.get(by.number - 1)! });
    steps.push({ text: texts.get(by.number)!, by });
  });
  // And those after the last of others.
  if (others.at(-1)!.number !== note.revision) steps.push({ text: note.content });

  return placesOf(steps, parse);
}

/**
 * The changes of others in the note, for the counter and the review, and the moment the note is read: it is marked as seen
 * here, after the start of the count was taken from what was seen before. It is loaded again only when the note itself
 * changes, not on every poll. Until the new one has come, `data` is that of the text before. Without it, because it could
 * not be loaded, the note has no changes to show; one that is under review stays as it is until a load succeeds.
 * `onReplace` is called while the text under review is still on screen, and `onGone` while the counter and the panel are.
 */
export function useReview(note: Note, { onReplace, onGone }: { onReplace: () => void; onGone: () => void }) {
  const [data, setData] = useState<Review>();
  const [open, setOpen] = useState(false);
  // What a load that ends later has to know.
  const reviewing = useRef(false);
  const [attempt, setAttempt] = useState(0);
  const failed = useRef(false);
  const key = keyOf(note);
  const replace = useEffectEvent(onReplace);
  const gone = useEffectEvent(onGone);

  const show = (next: boolean) => {
    reviewing.current = next;
    setOpen(next);
  };

  // A poll brings a new note object, and that is when a load that failed is tried again.
  useEffect(() => {
    if (failed.current) {
      failed.current = false;
      setAttempt((last) => last + 1);
    }
  }, [note]);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    startReading(note);

    (async () => {
      const revisions = await getRevisions(note.id, signal);
      if (signal.aborted) return;

      // The first revision is the note itself, not a change. Of those without a source nobody knows who made them.
      const byOthers = ({ source, actor }: RevisionSummary) => source === "cli" || source === "api" || isAnotherPerson(actor);
      const others = revisions.filter((revision) => revision.number > 1 && revision.number <= note.revision && byOthers(revision)).sort((a, b) => a.number - b.number);
      const { base, viewed } = reading(note.id)!;
      // Changes that the person has looked at give way to those that came after. Not while they are looking.
      const from = !reviewing.current && viewed !== undefined && others.some(({ number }) => number > viewed) ? viewed : base;
      const since = others.filter(({ number }) => number > from).slice(-mostRevisions);

      const places = await load(note, since, signal);
      if (signal.aborted) return;

      // The review was opened meanwhile, on the changes since another revision: those are the ones to add to.
      if (reviewing.current && reading(note.id)!.base !== from) return setAttempt((last) => last + 1);

      // What comes while the person looks is looked at too.
      if (reviewing.current) keepReading(note.id, { base: from, viewed: note.revision });
      if (!places.length) {
        gone();
        show(false);
      } else if (reviewing.current) replace();
      setData({ revision: note.revision, content: note.content, base: from, latest: since.at(-1)?.number ?? 0, places });
    })().catch(() => {
      if (signal.aborted) return;
      failed.current = true;
      if (reviewing.current) return;
      gone();
      setData(undefined);
    });

    return () => controller.abort();
    // `note` is read when its key changes, and `attempt` is the retry.
  }, [key, attempt]);

  const viewed = data && reading(note.id)?.viewed;

  return {
    data,
    open,
    /** Not looked at yet. */
    unread: !!data && !open && (viewed === undefined || viewed < data.latest),
    start: () => {
      keepReading(note.id, { base: data!.base, viewed: data!.revision });
      show(true);
    },
    close: () => {
      show(false);
      // What was kept for the review is of an older text.
      if (failed.current) setData(undefined);
    },
  };
}
