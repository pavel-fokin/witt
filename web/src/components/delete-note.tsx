import { useId, useState } from "react";
import { useNavigate } from "react-router";
import { deleteNote, HttpError } from "../api";
import { Button, buttonClass } from "./ui/button";

/** The dialog that asks before a note goes to the trash, and then takes the person to the list. It is opened with `showModal()`, from the note menu: outside the menu, which hides when an item is pressed. */
export function DeleteDialog({ id, ref: dialog }: { id: string; ref: React.RefObject<HTMLDialogElement | null> }) {
  const titleId = useId();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  const confirm = async () => {
    setBusy(true);
    setError(undefined);

    try {
      await deleteNote(id);
      dialog.current?.close();
      navigate("/");
    } catch (failure) {
      setError(failure instanceof HttpError ? failure.message : "Cannot reach the server. Nothing was deleted.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <dialog
      ref={dialog}
      aria-labelledby={titleId}
      onClose={() => setError(undefined)}
      className="m-auto w-[min(24rem,calc(100%-2rem))] rounded-xl border border-border bg-panel p-5 text-text"
    >
      <h1 id={titleId} className="text-lg font-semibold">
        Delete this note?
      </h1>
      <p className="mt-2 text-sm text-muted">It goes to the trash, where you can restore it for 30 days.</p>
      <p role="alert" className="mt-2 min-h-5 text-sm text-accent">
        {error}
      </p>
      <form method="dialog" className="mt-3 flex justify-end gap-2">
        {/* The safe choice has the focus. */}
        <button autoFocus type="submit" className={buttonClass("secondary")}>
          Cancel
        </button>
        <Button variant="primary" disabled={busy} onClick={confirm}>
          Delete
        </Button>
      </form>
    </dialog>
  );
}
