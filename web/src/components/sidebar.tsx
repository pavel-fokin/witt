import { useEffect, useId, useRef } from "react";
import { Link, NavLink, useLocation } from "react-router";
import { useDesktop } from "../hooks/use-desktop";
import { useRoot } from "../loaders";
import { cross, Icon, panel, plus } from "./icon";
import { Search, Tags } from "./note-filter";
import { buttonClass, IconButton } from "./ui/button";
import { UserMenu } from "./user-menu";

const hasInvoker = typeof HTMLButtonElement !== "undefined" && "commandForElement" in HTMLButtonElement.prototype;
const hasClosedBy = typeof HTMLDialogElement !== "undefined" && "closedBy" in HTMLDialogElement.prototype;

function isOutside(event: PointerEvent, dialog: HTMLDialogElement) {
  const rect = dialog.getBoundingClientRect();

  return event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom;
}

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
  const drawerId = useId();
  const drawer = useRef<HTMLDialogElement>(null);

  // Safari lacks `closedby="any"`; require both press and release outside so text-selection drags don't dismiss.
  useEffect(() => {
    const dialog = drawer.current;
    if (!dialog || hasClosedBy) return;

    let pressedOutside = false;

    const onDown = (event: PointerEvent) => {
      pressedOutside = isOutside(event, dialog);
    };

    const onUp = (event: PointerEvent) => {
      if (pressedOutside && isOutside(event, dialog)) dialog.close();
      pressedOutside = false;
    };

    dialog.addEventListener("pointerdown", onDown);
    dialog.addEventListener("pointerup", onUp);

    return () => {
      dialog.removeEventListener("pointerdown", onDown);
      dialog.removeEventListener("pointerup", onUp);
    };
  }, []);

  // Moving between notes keeps the same page mounted, so a followed link has to close the drawer itself.
  const closeOnLink = (event: React.MouseEvent<HTMLDialogElement>) => {
    if ((event.target as Element).closest("a")) event.currentTarget.close();
  };

  const openProps = {
    command: "show-modal",
    commandfor: drawerId,
    onClick: hasInvoker ? undefined : () => drawer.current?.showModal(),
  } as React.ComponentProps<"button">;

  const closeProps = {
    command: "close",
    commandfor: drawerId,
    onClick: hasInvoker ? undefined : () => drawer.current?.close(),
    // `showModal()` focuses the element with the attribute, not the first link (the wordmark). React's `autoFocus` sets none.
    ref: (button: HTMLButtonElement | null) => button?.setAttribute("autofocus", ""),
  } as React.ComponentProps<"button">;

  return (
    <>
      <IconButton label="Open navigation" {...openProps}>
        <Icon d={panel} />
      </IconButton>
      <dialog
        ref={drawer}
        id={drawerId}
        aria-label="Navigation"
        {...({ closedby: "any" } as Record<string, string>)}
        onClick={closeOnLink}
        className="sidebar-drawer h-dvh max-h-none w-72 max-w-full border-r border-border bg-bg pb-[env(safe-area-inset-bottom)] text-text"
      >
        <Panel
          close={
            <IconButton label="Close navigation" {...closeProps}>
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
          <ul className="grid grid-cols-1 gap-0.5">
            {shown.map((note) => (
              <li key={note.id}>
                <NavLink to={{ pathname: `/notes/${note.id}`, search }} title={note.title} className={navItem}>
                  <span className="min-w-0 truncate">{note.title}</span>
                </NavLink>
              </li>
            ))}
          </ul>
        )}
      </nav>

      <UserMenu username={username} />
    </div>
  );
}

/** The class of a NavLink row, marked by background, text colour, and a leading bar when `aria-current="page"`. */
const navItem =
  "relative flex h-11 items-center rounded-md px-3 text-sm text-muted hover:bg-border/50 hover:text-text pointer-fine:h-8 aria-[current=page]:bg-border/50 aria-[current=page]:text-text aria-[current=page]:before:absolute aria-[current=page]:before:inset-y-2 aria-[current=page]:before:left-0 aria-[current=page]:before:w-0.5 aria-[current=page]:before:rounded-full aria-[current=page]:before:bg-text aria-[current=page]:forced-colors:border aria-[current=page]:forced-colors:border-current";

function Wordmark({ search }: { search: string }) {
  return (
    <Link to={{ pathname: "/", search }} className="font-mono text-xl font-medium tracking-tight whitespace-nowrap">
      witt<span className="text-accent">.</span>
    </Link>
  );
}
