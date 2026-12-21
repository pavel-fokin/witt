import { Link, Navigate } from "react-router";
import { Icon, plus } from "../components/icon";
import { NoteList } from "../components/note-list";
import { column, PageHeader, PageTitle } from "../components/page-header";
import { SearchButton } from "../components/search";
import { SyncStatus } from "../components/sync-status";
import { TrashLink } from "../components/trash-link";
import { buttonClass } from "../components/ui/button";
import { UserMenu } from "../components/user-menu";
import { useDesktop } from "../hooks/use-desktop";
import { useRoot } from "../loaders";

/** Below md, the list of notes. From md up the list is in the column already, so the latest note opens. With no notes, offers the first. */
export function Home() {
  const { username, signOut, notes } = useRoot();
  const desktop = useDesktop();

  if (desktop && notes.length > 0) return <Navigate to={`/notes/${notes[0].id}`} replace />;

  if (desktop) {
    return (
      <>
        <PageHeader title="Notes" />
        <div className={`${column} flex flex-col items-start gap-4`}>
          <FirstNote />
        </div>
      </>
    );
  }

  return (
    <>
      <PageHeader
        title="Notes"
        back={<h1 className="px-2 text-2xl font-semibold tracking-tight app:sr-only">witt</h1>}
        actions={
          <>
            <SearchButton />
            <Link to="/new" aria-label="New note" className={buttonClass("ghost", "icon")}>
              <Icon d={plus} />
            </Link>
          </>
        }
      />
      {notes.length > 0 ? (
        <nav aria-label="Notes" className="flex-1 px-1 pt-3">
          <NoteList large />
        </nav>
      ) : (
        <div className="flex flex-1 flex-col items-start gap-4 px-4 pt-3">
          <FirstNote />
        </div>
      )}
      <div className="px-1 pb-[max(env(safe-area-inset-bottom),0.75rem)]">
        <SyncStatus />
        <TrashLink />
        <UserMenu username={username} signOut={signOut} />
      </div>
    </>
  );
}

const FirstNote = () => (
  <>
    <PageTitle>No notes yet</PageTitle>
    <Link to="/new" className={buttonClass("primary")}>
      <Icon d={plus} />
      New note
    </Link>
  </>
);
