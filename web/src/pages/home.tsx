import { useContext } from "react";
import { Link } from "react-router";
import { Icon, plus } from "../components/icon";
import { NoteList } from "../components/note-list";
import { column, listColumn, PageHeader, PageTitle } from "../components/page-header";
import { PanelButton, PanelContext } from "../components/panel";
import { SearchButton } from "../components/search";
import { SyncStatus } from "../components/sync-status";
import { ListHeading, TagRow, useFilter } from "../components/tag-filter";
import { buttonClass } from "../components/ui/button";
import { useDesktop } from "../hooks/use-desktop";
import { useRoot } from "../loaders";

/** The list of notes. With none, offers the first. */
export function Home() {
  const { notes } = useRoot();
  const { chosen } = useFilter();
  const { docked } = useContext(PanelContext);
  const desktop = useDesktop();
  // A note scrolled to lands below what stays under the header: the row of tags, "Not synced" or both.
  const tagsRoom = chosen.length > 0 ? "[&_a]:scroll-mt-14" : "";
  const unsyncedRoom = chosen.length > 0 ? "unsynced:[&_a]:scroll-mt-23" : "unsynced:[&_a]:scroll-mt-9";

  return (
    <>
      <PageHeader
        title="Notes"
        back={
          <>
            {!desktop && <PanelButton />}
            <ListHeading />
          </>
        }
        actions={
          <>
            <SearchButton />
            <Link to="/new" aria-label="New note" title="New note" className={`${buttonClass("ghost", "icon")} pointer-coarse:min-w-11`}>
              <Icon d={plus} />
            </Link>
          </>
        }
      />
      {/* Stays under the header as the list scrolls. */}
      <div className={`sticky top-[calc(var(--seen-top)+3.75rem)] z-5 bg-bg ${listColumn}`}>
        {!docked && <SyncStatus className="px-5 md:px-3" />}
        <TagRow />
      </div>
      {notes.length > 0 ? (
        <nav
          aria-label="Notes"
          className={`flex-1 px-1 pt-3 pb-[max(env(safe-area-inset-bottom),0.75rem)] md:pb-16 ${listColumn} ${tagsRoom} ${docked ? "" : unsyncedRoom}`}
        >
          <NoteList large={!desktop} />
        </nav>
      ) : (
        <div className={`flex flex-1 flex-col items-start gap-4 ${desktop ? column : "px-4 pt-3"}`}>
          <PageTitle>No notes yet</PageTitle>
          <Link to="/new" className={buttonClass("primary")}>
            <Icon d={plus} />
            New note
          </Link>
        </div>
      )}
    </>
  );
}
