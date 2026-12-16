import { Link, Navigate, useLocation } from "react-router";
import { PageHeader, PageTitle, column } from "../components/page-header";
import { buttonClass } from "../components/ui/button";
import { Icon, plus } from "../components/icon";
import { useRoot } from "../loaders";

/** Opens the most recently updated note; with no notes, offers the first. */
export function Home() {
  const { all } = useRoot();
  const { search } = useLocation();

  if (all.length > 0) return <Navigate to={{ pathname: `/notes/${all[0].id}`, search }} replace />;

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
