import { useLocation, useNavigate } from "react-router";
import { Editor } from "../components/editor";
import { useSaving } from "../hooks/use-saving";

export function NewNote() {
  const { key } = useLocation();

  // "New note" pressed here again starts another one.
  return <NewNotePage key={key} />;
}

function NewNotePage() {
  const navigate = useNavigate();
  const saving = useSaving();

  return <Editor saving={saving} onDone={(_, note) => navigate(note ? `/notes/${note.id}` : "/", { replace: true })} />;
}
