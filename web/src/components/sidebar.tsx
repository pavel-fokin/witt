import { useEffect, useRef } from "react";
import { Link, NavLink, useLocation } from "react-router";
import { useRoot } from "../loaders";
import { useChangedSinceRead } from "../seen";
import { groupByTime } from "../time";
import { cross, Icon, panel, plus } from "./icon";
import { buttonClass, IconButton } from "./ui/button";
import { UserMenu } from "./user-menu";

/** The column of notes from md up. Below md the page's header holds the button that slides the same panel in. */
export const Sidebar = () => <Panel />;

/** The button that slides the sidebar's panel in over the page, below md. */
export function NavigationDrawer() {
  const drawer = useRef<HTMLDialogElement>(null);

  // A click on the backdrop lands on the dialog itself. Moving between notes keeps the same page mounted, so a
  // followed link has to close the drawer too.
  const closeOnClick = (event: React.MouseEvent<HTMLDialogElement>) => {
    if (event.target === event.currentTarget || (event.target as Element).closest("a")) event.currentTarget.close();
  };

  return (
    <>
      <IconButton label="Open navigation" onClick={() => drawer.current?.showModal()}>
        <Icon d={panel} />
      </IconButton>
      <dialog
        ref={drawer}
        aria-label="Navigation"
        onClick={closeOnClick}
        className="sidebar-drawer h-dvh max-h-none w-72 max-w-full border-r border-border bg-bg pb-[env(safe-area-inset-bottom)] text-text"
      >
        <Panel
          close={
            <IconButton
              label="Close navigation"
              onClick={() => drawer.current?.close()}
              // `showModal()` focuses the element with the attribute, not the first link (the wordmark). React's `autoFocus` sets none.
              ref={(button) => button?.setAttribute("autofocus", "")}
            >
              <Icon d={cross} />
            </IconButton>
          }
        />
      </dialog>
    </>
  );
}

function Panel({ close }: { close?: React.ReactNode }) {
  const { username, notes } = useRoot();
  const { pathname } = useLocation();
  const isChanged = useChangedSinceRead();
  const list = useRef<HTMLElement>(null);

  // A note opened from the search may be far down the list.
  useEffect(() => {
    list.current?.querySelector("[aria-current=page]")?.scrollIntoView({ block: "nearest" });
  }, [pathname]);

  return (
    <div className="flex h-full flex-col gap-3 p-3">
      <div className="flex items-center justify-between gap-2 pl-3">
        <Wordmark />
        <div className="flex items-center gap-1">
          <Link to="/new" className={buttonClass("ghost")}>
            <Icon d={plus} />
            New note
          </Link>
          {close}
        </div>
      </div>

      {/* The list scrolls on its own, so the user menu stays put. */}
      <nav ref={list} aria-label="Notes" className="scroll-list -mx-1 min-h-0 flex-1 overflow-y-auto px-1">
        {notes.length === 0 ? (
          <p className="px-3 py-2 text-sm text-faint">No notes yet</p>
        ) : (
          groupByTime(notes).map(({ label, items }) => (
            <section key={label} className="mb-5">
              <h2 className="px-3 pb-1 text-xs font-medium text-faint">{label}</h2>
              <ul>
                {items.map((note) => (
                  <li key={note.id}>
                    <NavLink to={`/notes/${note.id}`} title={note.title} className={navItem}>
                      <span className="min-w-0 flex-1 truncate">{note.title}</span>
                      {isChanged(note) && <ChangedDot />}
                    </NavLink>
                  </li>
                ))}
              </ul>
            </section>
          ))
        )}
      </nav>

      <UserMenu username={username} />
    </div>
  );
}

/** The class of a NavLink row, marked by background, text colour and weight when `aria-current="page"`. 16px on touch. */
const navItem =
  "flex h-11 items-center rounded-md px-3 text-base text-muted hover:bg-selected/60 hover:text-text pointer-fine:h-8 pointer-fine:text-sm aria-[current=page]:bg-selected aria-[current=page]:font-medium aria-[current=page]:text-text aria-[current=page]:forced-colors:border aria-[current=page]:forced-colors:border-current";

const ChangedDot = () => (
  <span title="Changed since you read it" className="ml-2 size-1.5 flex-none rounded-full bg-accent forced-colors:bg-[CanvasText]">
    <span className="sr-only">, changed since you read it</span>
  </span>
);

function Wordmark() {
  return (
    <Link to="/" className="text-2xl font-semibold tracking-tight whitespace-nowrap">
      witt
    </Link>
  );
}
