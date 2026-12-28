import { useState } from "react";
import { useRevalidator } from "react-router";
import { HttpError, restoreNote } from "../api";
import { ArchivedMark } from "../components/archived";
import { column, PageHeader } from "../components/page-header";
import { PlaceHeading } from "../components/page-heading";
import { Button } from "../components/ui/button";
import { useRoot } from "../loaders";
import { formatDateTime } from "../time";

/** The notes deleted in the last 30 days, each with the time it was deleted and a way to restore it. */
export function Trash() {
  const { deleted: notes } = useRoot();
  const revalidator = useRevalidator();
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState<string>();

  const restore = async (id: string) => {
    setBusy(id);
    setError(undefined);

    try {
      await restoreNote(id);
      await revalidator.revalidate();
    } catch (failure) {
      setError(failure instanceof HttpError ? failure.message : "Cannot reach the server. Nothing was restored.");
    } finally {
      setBusy(undefined);
    }
  };

  return (
    <>
      <PageHeader title="Recently deleted" heading={<PlaceHeading>Recently deleted</PlaceHeading>} />
      <div className={`${column} flex flex-col gap-3`}>
        <p className="text-sm text-faint">Deleted notes stay here for 30 days. After that they leave this list, but are not erased.</p>
        {error && (
          <p role="alert" className="text-sm text-accent">
            {error}
          </p>
        )}
        {notes.length === 0 ? (
          <p className="text-muted">No deleted notes.</p>
        ) : (
          <ul>
            {notes.map((note) => (
              <li key={note.id} className="flex items-center gap-3 border-b border-border py-2 last:border-0">
                <div className="min-w-0 flex-1">
                  <p className="truncate">{note.title}</p>
                  <p className="flex items-center gap-2 text-xs text-faint">
                    Deleted {formatDateTime(note.deletedAt)}
                    {/* It goes back to the archive. */}
                    {note.archived && <ArchivedMark />}
                  </p>
                </div>
                <Button
                  variant="secondary"
                  disabled={busy === note.id}
                  onClick={() => restore(note.id)}
                  aria-label={`Restore ${note.title}`}
                >
                  Restore
                </Button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </>
  );
}
