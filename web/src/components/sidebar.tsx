import { useContext, useEffect, useRef } from "react";
import { Link, useLocation } from "react-router";
import { Icon, plus } from "./icon";
import { NoteList } from "./note-list";
import { PanelButton, PanelContext } from "./panel";
import { SyncStatus } from "./sync-status";
import { ListHeading, TagRow } from "./tag-filter";
import { buttonClass } from "./ui/button";

/** The column of notes, from md up. Below md the home page shows the same. */
export function Sidebar() {
  const { docked } = useContext(PanelContext);
  const { pathname } = useLocation();
  const list = useRef<HTMLElement>(null);

  // A note opened from the search may be far down the list.
  useEffect(() => {
    list.current?.querySelector("[aria-current=page]")?.scrollIntoView({ block: "nearest" });
  }, [pathname]);

  return (
    <div className="flex h-full flex-col">
      {/* Without the dock this is the top left corner of the window. */}
      <header className={`flex h-15 flex-none items-center gap-1 px-2 ${docked ? "" : "window-buttons:pl-20"}`}>
        <PanelButton />
        <ListHeading level="h2" className="flex-1 text-base" />
        <Link to="/new" aria-label="New note" title="New note" className={`${buttonClass("ghost", "icon")} flex-none pointer-coarse:min-w-11`}>
          <Icon d={plus} />
        </Link>
      </header>
      <TagRow />

      {/* The list scrolls on its own, so what is around it stays put. Relative, so that its sr-only texts scroll in it and do not stretch the page. */}
      <nav ref={list} aria-label="Notes" data-list-scroll className="scroll-list relative min-h-0 flex-1 overflow-y-auto px-2 pt-2">
        <NoteList />
      </nav>

      <SyncStatus />
    </div>
  );
}
