import { createContext, useContext, useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Link, NavLink, useLocation, useMatch, useNavigate } from "react-router";
import { firstShown, scrollToPlace } from "../caret";
import { moveFocus } from "../focus";
import { useDesktop } from "../hooks/use-desktop";
import type { Handover } from "../hooks/use-handover";
import { isMac, useShortcut } from "../hooks/use-shortcut";
import { useRoot } from "../loaders";
import { cross, Icon, panel, search } from "./icon";
import { focusHeading } from "./page-heading";
import { OpenSearch } from "./search";
import { SyncStatus } from "./sync-status";
import { countTags, nameOf, NoteCount, untagged, useFilter, useViews, withTags } from "./tag-filter";
import { IconButton, headerIconClass } from "./ui/icon-button";
import { row, UserMenu } from "./user-menu";

const buttonId = "panel-button";
/** How far from the top the first line under the page header is. */
const line = 80;
/** What the dialog returns when a choice closes it. */
const picked = "picked";

/**
 * The panel of the search, the views, the tags, the archive, the trash and the user menu. From md up it is docked at the left of every page, unless the person
 * has hidden it; below md it is a dialog over the page.
 */
export function usePanelState() {
  const desktop = useDesktop();
  const { pathname } = useLocation();
  const [kept, setKept] = useState(readShown);
  const [open, setOpen] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const dock = useRef<HTMLDivElement>(null);
  const held = useRef<Line>(undefined);
  const docked = desktop && kept;
  const close = () => dialog.current?.close();

  // The page or its layout under the dialog has changed.
  useEffect(() => close(), [desktop, pathname]);

  /** The text changes its width with the dock, and the line being read stays where it is, at every step of the way. */
  const keepLine = (reading: Line) => {
    // Its own object, so that the end of an earlier move, cut short by this one, forgets nothing.
    const moving = (held.current = { ...reading });
    const observer = new ResizeObserver(moving.putBack);
    observer.observe(moving.text);
    const end = () => {
      observer.disconnect();
      if (held.current === moving) held.current = undefined;
    };

    moving.putBack();
    Promise.all(dock.current!.getAnimations().map((animation) => animation.finished)).then(moving.putBack).then(end, end);
  };

  const toggle = () => {
    if (!desktop) {
      if (dialog.current!.open) return close();

      flushSync(() => setOpen(true));
      dialog.current!.returnValue = "";
      dialog.current!.showModal();
      moveFocus(dialog.current!.querySelector<HTMLElement>("nav button"), false);
      return;
    }

    // The button moves between the panel and the page header, and the panel goes: the focus goes along.
    const focused = document.activeElement?.closest(`#${buttonId}, .panel-dock`);
    hideMenu(dock.current!);
    // While the panel still moves, the line is the one from before it started.
    const reading = held.current ?? holdLine();
    flushSync(() => setKept(!kept));
    keepShown(!kept);
    if (focused) focusButton();
    if (reading) keepLine(reading);
  };

  // Where there is no button for the panel, there is no shortcut either.
  useShortcut("Backslash", toggle, () => (desktop || !!document.getElementById(buttonId)) && (!!dialog.current?.open || !document.querySelector("dialog[open]")));

  const onClose = () => {
    setOpen(false);
    hideMenu(dialog.current!);
    // Without a choice the focus goes to the button on the page now, which may not be the one that opened the dialog.
    if (dialog.current!.returnValue !== picked) focusButton();
  };

  return { dialog, dock, docked, expanded: docked || open, toggle, close, onClose };
}

export const PanelContext = createContext<ReturnType<typeof usePanelState>>(null!);

/** The user menu would stay open unseen, and take the next Escape. */
const hideMenu = (within: HTMLElement) => within.querySelector<HTMLElement>(":popover-open")?.hidePopover();

/** The button for the panel or, in a header without one, the field of the find bar. An edit below md has neither. */
const focusButton = () => moveFocus(document.getElementById(buttonId) ?? document.querySelector<HTMLElement>("main header input"));

/** At the right of the docked panel's header, or without the dock at the left of the page's. */
export function PanelButton() {
  const desktop = useDesktop();
  const { docked, expanded, toggle } = useContext(PanelContext);

  return (
    <IconButton
      id={buttonId}
      label="Panel"
      shortcut={`${isMac ? "⌘" : "Ctrl+"}\\`}
      // In the page header it is near the left edge of the window.
      toRight={!docked}
      aria-expanded={expanded}
      aria-keyshortcuts={isMac ? "Meta+\\" : "Control+\\"}
      // Docking takes no focus from an edit, and a dialog gives it back to the button, also in Safari, where a press does not focus one.
      onMouseDown={(event) => desktop && event.preventDefault()}
      onClick={(event) => {
        if (!desktop) moveFocus(event.currentTarget);
        toggle();
      }}
      className={headerIconClass}
    >
      <Icon d={panel} />
    </IconButton>
  );
}

/** The panel beside the page, from md up. */
export function PanelDock() {
  const desktop = useDesktop();
  const { dock, docked } = useContext(PanelContext);
  if (!desktop) return null;

  return (
    // Hidden it stays, without any width, so that it can close and open in steps. It clips what is in it, which so
    // keeps its width and does not rewrap.
    <div ref={dock} inert={!docked} className="panel-dock sticky top-0 flex h-dvh w-54 flex-none justify-end overflow-clip inert:invisible inert:w-0">
      <div className="w-54 flex-none border-r border-border">
        <PanelContent dock />
      </div>
    </div>
  );
}

export function PanelDialog() {
  const desktop = useDesktop();
  const { dialog, close, onClose } = useContext(PanelContext);

  return (
    <dialog
      ref={dialog}
      aria-label="Panel"
      onClose={onClose}
      // A click on the backdrop lands on the dialog itself, and a link leads away from the panel.
      onClick={(event) => (event.target === event.currentTarget || (event.target as Element).closest("a")) && close()}
      className="panel-dialog m-0 h-dvh max-h-none w-75 max-w-[84vw] flex-col overflow-hidden border-r border-border bg-panel text-text open:flex"
    >
      {!desktop && <PanelContent />}
    </dialog>
  );
}

/** `dock` is the panel beside the page, not the one in the dialog. */
function PanelContent({ dock = false }: { dock?: boolean }) {
  const { notes, archived, deleted, username, signOut } = useRoot();
  const { chosen, choose } = useFilter();
  const { top, parent, current } = useViews();
  const { dialog, docked, close } = useContext(PanelContext);
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const openSearch = useContext(OpenSearch);
  const [all, setAll] = useState(false);
  const tagList = useRef<HTMLUListElement>(null);
  // The archive, the trash and the settings are places of their own, with none of the notes in the list.
  const inArchive = useMatch("/archive");
  const inTrash = useMatch("/trash");
  const inSettings = useMatch("/settings/*");
  const listed = !inArchive && !inTrash && !inSettings;
  const uses = countTags(notes);
  // The tags of the view are told by its own row.
  const isChosen = (tag: string) => chosen.includes(tag) && !(current ?? parent)?.tags.includes(tag);
  // A chosen tag stays, to be seen as chosen, when it has lost its notes.
  const tags = [...new Set([...uses.keys(), ...chosen.filter(isChosen)])]
    .filter((tag) => tag !== untagged)
    .sort((a, b) => (uses.get(b) ?? 0) - (uses.get(a) ?? 0) || a.localeCompare(b));
  // A chosen tag is seen also in the short list. One tag beyond it takes no more room than "1 more".
  const long = tags.length > often + 1;
  const shown = long && !all ? tags.filter((tag, place) => place < often || isChosen(tag)) : tags;

  /** The button goes below the tags that come, so the focus goes to the first of them. */
  const toggleAll = () => {
    flushSync(() => setAll(!all));
    if (!all) moveFocus(tagList.current!.querySelectorAll("button")[tags.findIndex((tag) => !shown.includes(tag))], false);
  };

  /** Closes the dialog, if the panel is in it, and says where the focus goes from there. */
  const leaveDialog = (focus: () => void) => {
    if (!dialog.current?.open) return;

    dialog.current.close(picked);
    focus();
  };

  const pick = (tags: string[]) => {
    // From another page the choice is made on arrival at the list, as an edit may keep the person where they are.
    if (pathname !== "/") {
      // Closed first, or the heading of the list could not take the focus.
      dialog.current?.close(picked);
      return navigate("/", { state: { choose: tags } });
    }

    flushSync(() => choose(tags));
    leaveDialog(focusHeading);
  };

  // Below md the search takes the place of the dialog, in the same press, or iOS shows no keyboard for the field. The
  // focus goes to the panel button first: the search gives it back there when it closes without a choice.
  const goToSearch = () => {
    leaveDialog(focusButton);
    openSearch();
  };

  const placeRow = (label: React.ReactNode, count: number, current: boolean, onClick: () => void, look = "") => (
    <button type="button" aria-current={current || undefined} onClick={onClick} className={`${placeRowLook} ${look}`}>
      <PlaceLabel label={label} count={count} />
    </button>
  );

  /** A place with a page of its own. Without notes it is there only while the person is on that page. */
  const placeLink = (to: string, label: string, count: number, current: boolean) =>
    (count > 0 || current) && (
      <NavLink to={to} end state={{ fromPanel: true } satisfies Handover} className={`${placeRowLook} ${quiet}`}>
        <PlaceLabel label={label} count={count} />
      </NavLink>
    );

  return (
    <div className="flex h-full min-h-0 flex-col">
      {/* In the Mac app the buttons of the window lie here, and the room by them moves the window. In the dialog its button is in line with them. */}
      <div className={`flex h-15 flex-none items-center pr-2 pl-5 ${dock ? "" : "window-buttons:h-13"}`}>
        <Link to="/" className="text-2xl font-semibold tracking-tight whitespace-nowrap app:hidden">
          witt
        </Link>
        <span className="ml-auto flex">
          {docked && <PanelButton />}
          {!dock && (
            <IconButton label="Close" shortcut="Esc" onClick={close} className={headerIconClass}>
              <Icon d={cross} />
            </IconButton>
          )}
        </span>
      </div>

      {/* Outside what scrolls, so that it stays in place. */}
      <div className="flex-none px-2">
        <button
          type="button"
          aria-keyshortcuts={isMac ? "Meta+K" : "Control+K"}
          // An edit keeps the focus, and has it back when the search closes.
          onMouseDown={(event) => event.preventDefault()}
          onClick={goToSearch}
          className={`${row} text-muted hover:text-text`}
        >
          <Icon d={search} />
          <span className="flex-1 text-left">Search</span>
          <kbd aria-hidden className="hidden font-sans text-xs text-faint pointer-fine:inline">
            {isMac ? "⌘K" : "Ctrl+K"}
          </kbd>
        </button>
      </div>

      {/* Relative, so that its sr-only texts scroll in it and do not stretch the page. */}
      <nav aria-label="Places and tags" className="scroll-list relative min-h-0 flex-1 overflow-y-auto overscroll-contain px-2 pb-3">
        {placeRow("All notes", notes.length, listed && chosen.length === 0, () => pick([]))}
        {top.length > 0 && (
          <ul aria-label="Views">
            {top.map((view) => (
              <li key={view.id}>{placeRow(view.name, withTags(notes, view.tags).length, listed && view === parent, () => pick(view.tags))}</li>
            ))}
          </ul>
        )}
        {placeLink("/archive", "Archive", archived.length, !!inArchive)}
        {placeLink("/trash", "Recently deleted", deleted.length, !!inTrash)}
        {uses.size > 0 && <hr className="mx-3 my-2 border-border" />}
        {tags.length > 0 && (
          <ul ref={tagList} aria-label="Tags">
            {shown.map((tag) => (
              <li key={tag}>
                {placeRow(
                  <>
                    <span className="text-faint">#</span>
                    {tag}
                  </>,
                  uses.get(tag) ?? 0,
                  listed && isChosen(tag),
                  () => pick([tag]),
                  quiet,
                )}
              </li>
            ))}
          </ul>
        )}
        {(all ? long : shown.length < tags.length) && (
          <button type="button" aria-expanded={all} onClick={toggleAll} className={`${placeRowLook} ${quiet}`}>
            {all ? "Show less" : `${tags.length - shown.length} more`}
            <span className="sr-only"> tags</span>
          </button>
        )}
        {(uses.has(untagged) || chosen.includes(untagged)) &&
          placeRow(nameOf(untagged), uses.get(untagged) ?? 0, listed && chosen.includes(untagged), () => pick([untagged]), quiet)}
      </nav>

      {/* Without the dock it is said over the list, also while the panel closes. */}
      {docked && <SyncStatus className="px-5" />}
      <div className="flex-none border-t border-border px-2 pt-2 pb-[max(env(safe-area-inset-bottom),0.75rem)]">
        <UserMenu username={username} signOut={signOut} />
      </div>
    </div>
  );
}

const PlaceLabel = ({ label, count }: { label: React.ReactNode; count: number }) => (
  <>
    <span className="min-w-0 flex-1 truncate text-left">{label}</span>
    <span className="font-normal text-faint tabular-nums">
      <NoteCount count={count} />
    </span>
  </>
);

// The focus ring is inside the row: the list clips what is outside it.
const placeRowLook = `${row} -outline-offset-2! aria-[current]:bg-selected aria-[current]:font-medium aria-[current]:forced-colors:border aria-[current]:forced-colors:border-current`;

/** The archive, the trash and the tags are quieter than the lists above them. */
const quiet = "text-muted hover:text-text aria-[current]:text-text";

/** This many tags, the most used, are in the short list. */
const often = 8;

/** The line being read in the text under the page header, and how to put it back where it was. */
type Line = { text: Element; putBack: () => void };

function holdLine(): Line | undefined {
  if (window.scrollY === 0) return;

  // The source of a note is in a field, which says no places: there the line keeps its share of the height, about.
  const source = document.querySelector("main .markdown-box");
  if (source) {
    const box = source.getBoundingClientRect();
    if (box.top >= line) return;

    const share = (line - box.top) / box.height;
    const putBack = () => {
      const { top, height } = source.getBoundingClientRect();
      // The person may have left the page meanwhile.
      if (source.isConnected) window.scrollBy(0, top + share * height - line);
    };
    return { text: source, putBack };
  }

  const text = document.querySelector<HTMLElement>("main :is(article, .ProseMirror)");
  const place = text && firstShown(text);
  if (place) return { text, putBack: () => text.isConnected && scrollToPlace(text, place) };
}

const shownKey = "panel";

function readShown(): boolean {
  try {
    return localStorage.getItem(shownKey) !== "hidden";
  } catch {
    return true;
  }
}

function keepShown(shown: boolean) {
  try {
    localStorage.setItem(shownKey, shown ? "shown" : "hidden");
  } catch {
    // Blocked or full: the panel is shown again after a reload.
  }
}
