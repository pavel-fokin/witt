import { useLocation, useNavigate } from "react-router";
import { Editor } from "../components/editor";
import { useListAddress } from "../components/tag-filter";
import type { NewNoteState } from "../hooks/use-handover";
import { useSaving } from "../hooks/use-saving";
import { untagged } from "../lists";

export function NewNote() {
  const { key, state } = useLocation();

  // "New note" pressed here again starts another one.
  return <NewNotePage key={key} tags={(state as NewNoteState | null)?.tags?.filter((tag) => tag !== untagged)} />;
}

function NewNotePage({ tags }: NewNoteState) {
  const navigate = useNavigate();
  const list = useListAddress();
  const saving = useSaving(undefined, undefined, tags);

  return <Editor saving={saving} onDone={(_, note) => navigate(note ? `/notes/${note.id}` : list, { replace: true })} />;
}
