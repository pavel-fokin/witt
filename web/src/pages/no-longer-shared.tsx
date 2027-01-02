import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { createNote } from "../api";
import { column, PageHeader, PageTitle } from "../components/page-header";
import { Button, buttonClass } from "../components/ui/button";
import { removeDraft, unsavedText } from "../drafts";
import { useRequest } from "../hooks/use-request";

/** In place of a note that its owner has taken back. What the person was writing in it meanwhile is still theirs. */
export function NoLongerShared({ id }: { id: string }) {
  const navigate = useNavigate();
  const [unsaved] = useState(() => unsavedText(id));
  const { busy, error, send } = useRequest();

  const keep = () =>
    send(async () => {
      const kept = await createNote({ content: unsaved! });
      removeDraft({ id });
      await navigate(`/notes/${kept.id}`, { replace: true });
    }, "Your text is kept in this browser.");

  return (
    <>
      <PageHeader title="No longer shared" />
      <div className={`${column} flex flex-col items-start gap-4`}>
        <PageTitle>No longer shared</PageTitle>
        <p className="text-muted">This note is no longer shared with you.</p>
        {unsaved && (
          <>
            <p className="text-muted">Your last changes were not saved in it. You can save the text as a note of your own.</p>
            {error && (
              <p role="alert" className="text-sm text-accent">
                {error}
              </p>
            )}
            <Button variant="primary" disabled={busy} onClick={keep}>
              Save as my note
            </Button>
          </>
        )}
        <Link to="/" className={buttonClass("secondary")}>
          Go home
        </Link>
      </div>
    </>
  );
}
