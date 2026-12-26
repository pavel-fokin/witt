import { useEffectEvent, useLayoutEffect, useState } from "react";
import { useLoaderData, useNavigationType, useOutletContext } from "react-router";
import { HttpError, updateNote } from "../api";
import { firstSeen, scrollToPlace } from "../caret";
import { Markdown } from "../components/markdown";
import { Back, column, PageHeader } from "../components/page-header";
import { Button } from "../components/ui/button";
import { useWide } from "../hooks/use-desktop";
import { useArrival, useHandOver } from "../hooks/use-handover";
import { useReadMark } from "../hooks/use-read-mark";
import { useHistory, type loadRevision } from "../loaders";
import { formatDateTime, formatFullDateTime } from "../time";

export type HistoryContext = {
  article: React.RefObject<HTMLElement | null>;
  /** The number of the version seen last. */
  opened?: string;
};

export function Revision() {
  const { revision, previous } = useLoaderData<Awaited<ReturnType<typeof loadRevision>>>();
  const { note } = useHistory();
  // Here and not in Version, which the list of the history shows too, and that is no read.
  useReadMark(note.id, { revision: revision.number }, `${note.id}/${revision.number}`);

  // The key starts every version anew: without the error of another one, and with a scroll to its own change.
  return <Version key={revision.number} version={revision} previous={previous?.content} />;
}

type Props = {
  version: { number: number; title: string; content: string; createdAt: string };
  /** The content of the version before, to show what changed. */
  previous?: string;
};

/** A note as it was. It cannot be changed here, only made current again. */
export function Version({ version, previous }: Props) {
  const { note } = useHistory();
  const wide = useWide();
  const { article } = useOutletContext<HistoryContext>();
  const { place } = useArrival();
  const chosen = useNavigationType() !== "POP";
  const handOver = useHandOver();
  const [restoring, setRestoring] = useState(false);
  const [error, setError] = useState("");
  const current = version.number === note.revision;

  // Before the paint, so the text stays where it was.
  const returnToPlace = useEffectEvent(() => place && scrollToPlace(article.current!, place));
  useLayoutEffect(() => void returnToPlace(), []);

  // Beside the list the next version is read where the last one was, and on a screen of its own from the top. A change
  // that would be off the screen there is missed, so the page goes to it. After a reload or a step back the person is
  // where they were.
  const showChange = useEffectEvent(() => chosen && article.current && scrollToChange(article.current, wide ? window.scrollY : 0));
  useLayoutEffect(() => void showChange(), []);

  // Nothing is lost, so nothing to confirm: the version replaced stays in the history.
  const restore = async () => {
    setRestoring(true);
    setError("");

    try {
      await updateNote(note.id, {
        content: version.content,
        reason: `Restored revision ${version.number} (${formatFullDateTime(version.createdAt)})`,
        revision: note.revision,
        hash: note.hash,
      });
      handOver(`/notes/${note.id}`, { fromHistory: true, place: firstSeen(article.current) });
    } catch (error) {
      setRestoring(false);
      if (!(error instanceof HttpError)) setError("Cannot reach the server. Nothing was restored.");
      else setError(error.status === 409 ? "The note has just changed. See the newest version first." : error.message);
    }
  };

  return (
    <>
      <PageHeader
        title={version.title}
        fade
        back={wide ? undefined : <Back to={`/notes/${note.id}/revisions`} label="History" />}
        actions={
          !current && (
            <Button variant="secondary" disabled={restoring} onClick={restore}>
              Restore this version
            </Button>
          )
        }
      />
      <div className={column}>
        {error && (
          <p role="alert" className="mb-3 rounded-lg bg-surface p-3 px-4 text-sm font-medium text-accent">
            {error}
          </p>
        )}
        {/* Beside the list of versions the current one is marked there, and the text stays where the note had it. */}
        {!(current && wide) && (
          <p className={`mb-4 text-sm ${current ? "text-muted" : "font-medium text-accent"}`}>
            {current ? "Current version" : "Old version"}, {formatDateTime(version.createdAt)}
          </p>
        )}
        <article ref={article}>
          <Markdown text={version.content} previous={previous} />
        </article>
      </div>
    </>
  );
}

/** Scrolls to `y`, or to the first change if none would be on screen there. */
function scrollToChange(root: HTMLElement, y: number) {
  const changes = [...root.querySelectorAll("[data-change]")];
  const isSeen = (change: Element) => {
    const { top, bottom } = change.getBoundingClientRect();
    const shift = window.scrollY - y;
    // Under the page header, and not just an edge of it.
    return bottom + shift > 80 && top + shift < window.innerHeight - 20;
  };

  if (changes.length > 0 && !changes.some(isSeen)) changes[0].scrollIntoView();
  else if (y !== window.scrollY) window.scrollTo(0, y);
}
