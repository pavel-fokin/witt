import { useId, useState } from "react";
import { useNavigate } from "react-router";
import { deleteNote, HttpError } from "../api";
import { namesOf } from "../sharing";
import { useListAddress } from "./tag-filter";
import { Button, buttonClass } from "./ui/button";
import { dialogClass } from "./ui/dialog";

/** The dialog that asks before a note goes to the trash, and then takes the person to the list. It is opened with `showModal()`, from the note menu: outside the menu, which hides when an item is pressed. */
export function DeleteDialog({ id, sharedWith, onDeleted, ref: dialog }: { id: string; sharedWith?: string[]; onDeleted: () => void; ref: React.RefObject<HTMLDialogElement | null> }) {
  const titleId = useId();
  const navigate = useNavigate();
  const list = useListAddress();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  const confirm = async () => {
    setBusy(true);
    setError(undefined);

    try {
      await deleteNote(id);
      onDeleted();
      dialog.current?.close();
      navigate(list);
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
      className={dialogClass}
    >
      <h1 id={titleId} className="text-lg font-semibold">
        Delete this note?
      </h1>
      <p className="mt-2 text-sm text-muted">
        {sharedWith && `It goes from ${namesOf(sharedWith)} too. `}
        It goes to Recently deleted, where you can restore it for 30 days{sharedWith && ", for yourself alone"}.
      </p>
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
