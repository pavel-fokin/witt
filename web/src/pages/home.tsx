import { Link, Navigate } from "react-router";
import { Icon, plus } from "../components/icon";
import { NoteList } from "../components/note-list";
import { column, PageHeader, PageTitle } from "../components/page-header";
import { PanelButton } from "../components/panel";
import { SearchButton } from "../components/search";
import { SyncStatus } from "../components/sync-status";
import { ListHeading, TagRow, useFilter } from "../components/tag-filter";
import { buttonClass } from "../components/ui/button";
import { useDesktop } from "../hooks/use-desktop";
import { useRoot } from "../loaders";

/** Below md, the list of notes. From md up the list is in the column already, so the latest note opens. With no notes, offers the first. */
export function Home() {
  const { notes } = useRoot();
  const { chosen } = useFilter();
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
        back={
          <>
            <PanelButton />
            <ListHeading level="h1" className="text-xl" />
          </>
        }
        actions={
          <>
            <SearchButton />
            <Link to="/new" aria-label="New note" className={buttonClass("ghost", "icon")}>
              <Icon d={plus} />
            </Link>
          </>
        }
      />
      {/* Stays under the header as the list scrolls. */}
      <div className="sticky top-[calc(var(--seen-top)+3.75rem)] z-5 bg-bg">
        <SyncStatus />
        <TagRow />
      </div>
      {notes.length > 0 ? (
        // A note scrolled to lands below what stays under the header: the row of tags, "Not synced" or both.
        <nav
          aria-label="Notes"
          className={`flex-1 px-1 pt-3 pb-[max(env(safe-area-inset-bottom),0.75rem)] ${chosen.length > 0 ? "[&_a]:scroll-mt-14 unsynced:[&_a]:scroll-mt-23" : "unsynced:[&_a]:scroll-mt-9"}`}
        >
          <NoteList large />
        </nav>
      ) : (
        <div className="flex flex-1 flex-col items-start gap-4 px-4 pt-3">
          <FirstNote />
        </div>
      )}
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
