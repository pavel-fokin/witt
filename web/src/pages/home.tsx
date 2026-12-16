import { Link, Navigate } from "react-router";
import { PageHeader, PageTitle, column } from "../components/page-header";
import { buttonClass } from "../components/ui/button";
import { Icon, plus } from "../components/icon";
import { useRoot } from "../loaders";

/** Opens the most recently updated note; with no notes, offers the first. */
export function Home() {
  const { notes } = useRoot();

  if (notes.length > 0) return <Navigate to={`/notes/${notes[0].id}`} replace />;

  return (
    <>
      <PageHeader title="witt" />
      <div className={`${column} flex flex-col items-start gap-4`}>
        <PageTitle>No notes yet</PageTitle>
        <Link to="/new" className={buttonClass("primary")}>
          New note
          <Icon d={plus} />
        </Link>
      </div>
    </>
  );
}
