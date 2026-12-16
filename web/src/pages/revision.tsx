import { useState } from "react";
import { useLoaderData, useNavigate } from "react-router";
import { HttpError, updateNote } from "../api";
import { Markdown } from "../components/markdown";
import { NoteMeta } from "../components/note-meta";
import { Back, column, PageHeader } from "../components/page-header";
import { Button } from "../components/ui/button";
import type { loadRevision } from "../loaders";
import { formatDateTime, formatFullDateTime } from "../time";
import { useHistory } from "./history";

/** A note as it was. It cannot be changed here, only made current again. */
export function Revision() {
  const revision = useLoaderData<Awaited<ReturnType<typeof loadRevision>>>();
  const { note } = useHistory();

  // The key drops the error of another version.
  return <Version key={revision.number} revision={revision} note={note} />;
}

type Props = { revision: Awaited<ReturnType<typeof loadRevision>>; note: ReturnType<typeof useHistory>["note"] };

function Version({ revision, note }: Props) {
  const navigate = useNavigate();
  const [restoring, setRestoring] = useState(false);
  const [error, setError] = useState("");
  const current = revision.number === note.revision;

  // Nothing is lost, so nothing to confirm: the version replaced stays in the history.
  const restore = async () => {
    setRestoring(true);
    setError("");

    try {
      await updateNote(note.id, {
        content: revision.content,
        tags: revision.tags,
        reason: `Restored revision ${revision.number} (${formatFullDateTime(revision.createdAt)})`,
        revision: note.revision,
      });
      navigate(`/notes/${note.id}`);
    } catch (error) {
      setRestoring(false);
      if (!(error instanceof HttpError)) setError("Cannot reach the server. Nothing was restored.");
      else setError(error.status === 409 ? "The note has just changed. See the newest version first." : error.message);
    }
  };

  return (
    <>
      <PageHeader
        title={revision.title}
        back={<Back to={`/notes/${note.id}/history`} label="History" />}
        actions={
          !current && (
            <Button variant="secondary" disabled={restoring} onClick={restore}>
              Restore this version
            </Button>
          )
        }
      />
      <article className={column}>
        {error && (
          <p role="alert" className="mb-3 rounded-lg bg-surface p-3 px-4 text-sm font-medium text-accent">
            {error}
          </p>
        )}
        <p className={`text-sm ${current ? "text-muted" : "font-medium text-accent"}`}>
          {current ? "Current version" : "Old version"}, {formatDateTime(revision.createdAt)}
        </p>
        <NoteMeta id={note.id} tags={revision.tags} />
        <Markdown text={revision.content} />
      </article>
    </>
  );
}
