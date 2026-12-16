import { useLocation, useNavigate } from "react-router";
import { Editor } from "../components/editor";

export function NewNote() {
  const navigate = useNavigate();
  const { key } = useLocation();

  // "New note" pressed here again starts another one.
  return <Editor key={key} onDone={(_, note) => navigate(note ? `/notes/${note.id}` : "/", { replace: true })} />;
}
