import { useRef } from "react";
import { Link, NavLink, useLocation } from "react-router";
import { useDesktop } from "../hooks/use-desktop";
import { useRoot } from "../loaders";
import { groupByTime } from "../time";
import { cross, Icon, panel, plus } from "./icon";
import { Search, Tags } from "./note-filter";
import { buttonClass, IconButton } from "./ui/button";
import { UserMenu } from "./user-menu";

/** A column on the left from md up. Below md the page's header holds the button that slides the same panel in. */
export function Sidebar() {
  if (!useDesktop()) return null;

  return (
    <aside className="sticky top-0 h-dvh w-72 flex-none border-r border-border">
      <Panel />
    </aside>
  );
}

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
  const { username, all, shown } = useRoot();
  const { search } = useLocation();

  return (
    <div className="flex h-full flex-col gap-3 p-3">
      <div className="flex items-center justify-between gap-2">
        <Wordmark search={search} />
        <div className="flex items-center gap-1">
          <Link to={{ pathname: "/new", search }} className={buttonClass("secondary")}>
            New note
            <Icon d={plus} />
          </Link>
          {close}
        </div>
      </div>

      <Search />
      <Tags />

      {/* The list scrolls on its own, so the search and the user menu stay put. */}
      <nav aria-label="Notes" className="scroll-list -mx-1 min-h-0 flex-1 overflow-y-auto px-1">
        {shown.length === 0 ? (
          <p className="px-3 py-2 text-sm text-faint">{all.length === 0 ? "No notes yet" : "Nothing found"}</p>
        ) : (
          groupByTime(shown).map(({ label, items }) => (
            <section key={label} className="mb-5">
              <h2 className="px-3 pb-1 text-xs font-medium text-faint">{label}</h2>
              <ul>
                {items.map((note) => (
                  <li key={note.id}>
                    <NavLink to={{ pathname: `/notes/${note.id}`, search }} title={note.title} className={navItem}>
                      <span className="min-w-0 truncate">{note.title}</span>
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

/** The class of a NavLink row, marked by background, text colour and weight when `aria-current="page"`. 16px on touch, like the search. */
const navItem =
  "flex h-11 items-center rounded-md px-3 text-base text-muted hover:bg-selected/60 hover:text-text pointer-fine:h-8 pointer-fine:text-sm aria-[current=page]:bg-selected aria-[current=page]:font-medium aria-[current=page]:text-text aria-[current=page]:forced-colors:border aria-[current=page]:forced-colors:border-current";

function Wordmark({ search }: { search: string }) {
  return (
    <Link to={{ pathname: "/", search }} className="text-2xl font-semibold tracking-tight whitespace-nowrap">
      witt
    </Link>
  );
}
