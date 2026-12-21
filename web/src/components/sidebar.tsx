import { useEffect, useRef } from "react";
import { Link, useLocation } from "react-router";
import { useRoot } from "../loaders";
import { Icon, plus } from "./icon";
import { SyncStatus } from "./sync-status";
import { TrashLink } from "./trash-link";
import { NoteList } from "./note-list";
import { buttonClass } from "./ui/button";
import { UserMenu } from "./user-menu";

/** The column of notes, from md up. Below md the home page shows the same. */
export function Sidebar() {
  const { username, signOut } = useRoot();
  const { pathname } = useLocation();
  const list = useRef<HTMLElement>(null);

  // A note opened from the search may be far down the list.
  useEffect(() => {
    list.current?.querySelector("[aria-current=page]")?.scrollIntoView({ block: "nearest" });
  }, [pathname]);

  return (
    <div className="flex h-full flex-col gap-3 p-3">
      <div className="flex items-center gap-2 pl-3">
        <Link to="/" className="text-2xl font-semibold tracking-tight whitespace-nowrap app:hidden">
          witt
        </Link>
        <Link to="/new" className={`${buttonClass("ghost")} ml-auto`}>
          <Icon d={plus} />
          New note
        </Link>
      </div>

      {/* The list scrolls on its own, so the user menu stays put. Relative, so that its sr-only texts scroll in it and do not stretch the page. */}
      <nav ref={list} aria-label="Notes" className="scroll-list relative -mx-1 min-h-0 flex-1 overflow-y-auto px-1">
        <NoteList />
      </nav>

      <SyncStatus />
      <TrashLink />
      <UserMenu username={username} signOut={signOut} />
    </div>
  );
}
