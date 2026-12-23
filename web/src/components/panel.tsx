import { createContext, useContext, useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Link, useLocation, useMatch } from "react-router";
import { firstSeen, scrollToPlace } from "../caret";
import { useDesktop, useWide } from "../hooks/use-desktop";
import { isMac, useShortcut } from "../hooks/use-shortcut";
import { useRoot } from "../loaders";
import { Icon, panel } from "./icon";
import { countTags, focusHeading, nameOf, untagged, useFilter } from "./tag-filter";
import { TrashLink } from "./trash-link";
import { buttonClass } from "./ui/button";
import { row, UserMenu } from "./user-menu";

const buttonId = "panel-button";
/** How far from the top the first line under the page header is. */
const line = 80;
/** What the dialog returns when a choice closes it. */
const picked = "picked";

/**
 * The panel of tags, the trash and the user menu. From lg up it is docked left of the list, unless the person has hidden
 * it or the history needs the room; otherwise it is a dialog over the page.
 */
export function usePanelState() {
  const wide = useWide();
  const desktop = useDesktop();
  const history = useMatch("/notes/:id/revisions/*") !== null;
  const { pathname } = useLocation();
  const [kept, setKept] = useState(readShown);
  const [open, setOpen] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const dockable = wide && !history;
  const docked = dockable && kept;
  const close = () => dialog.current?.close();

  // The panel has moved to the dock, or the page or its layout under it has changed.
  useEffect(() => close(), [docked, dockable, desktop, pathname]);

  const toggle = () => {
    if (!dockable) {
      if (dialog.current!.open) return close();

      flushSync(() => setOpen(true));
      dialog.current!.returnValue = "";
      dialog.current!.showModal();
      dialog.current!.querySelector<HTMLElement>("nav button")!.focus();
      return;
    }

    // The text changes its width with the dock, and the line being read stays where it is.
    const text = document.querySelector<HTMLElement>("main :is(article, .ProseMirror)");
    const place = window.scrollY > 0 ? firstSeen(text) : undefined;
    // The source of a note is in a field, which says no places: there the line keeps its share of the height, about.
    const source = document.querySelector("main .markdown-box");
    const box = source?.getBoundingClientRect();
    const share = box && window.scrollY > 0 && box.top < line ? (line - box.top) / box.height : undefined;
    flushSync(() => setKept(!kept));
    keepShown(!kept);
    if (place) scrollToPlace(text!, place);
    if (share !== undefined) {
      const { top, height } = source!.getBoundingClientRect();
      window.scrollBy(0, top + share * height - line);
    }
    // The focus was in the panel that is gone.
    if (document.activeElement === document.body) document.getElementById(buttonId)!.focus({ preventScroll: true });
  };

  // Where there is no button for the panel, there is no shortcut either.
  useShortcut("Backslash", toggle, () => !!document.getElementById(buttonId) && (!!dialog.current?.open || !document.querySelector("dialog[open]")));

  const onClose = () => {
    setOpen(false);
    // The user menu would stay open unseen, and take the next Escape.
    dialog.current!.querySelector<HTMLElement>(":popover-open")?.hidePopover();
    // Without a choice the focus goes to the button on the page now, which may not be the one that opened the dialog, or on a phone to the way back to the notes.
    if (dialog.current!.returnValue !== picked) (document.getElementById(buttonId) ?? document.querySelector<HTMLElement>("main header a"))?.focus({ preventScroll: true });
  };

  return { dialog, dockable, docked, expanded: docked || open, toggle, close, onClose };
}

export const PanelContext = createContext<ReturnType<typeof usePanelState>>(null!);

/** At the left of the list's header. */
export function PanelButton() {
  const { dockable, expanded, toggle } = useContext(PanelContext);

  return (
    <button
      id={buttonId}
      type="button"
      aria-label="Panel"
      title={`Panel (${isMac ? "⌘" : "Ctrl+"}\\)`}
      aria-expanded={expanded}
      aria-keyshortcuts={isMac ? "Meta+\\" : "Control+\\"}
      // Docking takes no focus from an edit, and a dialog gives it back to the button, also in Safari, where a press does not focus one.
      onMouseDown={(event) => dockable && event.preventDefault()}
      onClick={(event) => {
        if (!dockable) event.currentTarget.focus({ preventScroll: true });
        toggle();
      }}
      className={`${buttonClass("ghost", "icon")} flex-none pointer-coarse:min-w-11`}
    >
      <Icon d={panel} />
    </button>
  );
}

export function PanelDialog() {
  const { dialog, docked, close, onClose } = useContext(PanelContext);

  return (
    <dialog
      ref={dialog}
      aria-label="Panel"
      onClose={onClose}
      // A click on the backdrop lands on the dialog itself, and a link leads away from the panel.
      onClick={(event) => (event.target === event.currentTarget || (event.target as Element).closest("a")) && close()}
      className="panel-dialog m-0 h-dvh max-h-none w-75 max-w-[84vw] flex-col overflow-hidden border-r border-border bg-panel text-text open:flex"
    >
      {!docked && <PanelContent />}
    </dialog>
  );
}

export function PanelContent() {
  const { notes, username, signOut } = useRoot();
  const { chosen, choose } = useFilter();
  const { dialog } = useContext(PanelContext);
  const uses = countTags(notes);
  // A chosen tag stays, to be seen as chosen, when it has lost its notes.
  const tags = [...new Set([...uses.keys(), ...chosen])]
    .filter((tag) => tag !== untagged)
    .sort((a, b) => (uses.get(b) ?? 0) - (uses.get(a) ?? 0) || a.localeCompare(b));
  if (uses.has(untagged) || chosen.includes(untagged)) tags.push(untagged);

  const pick = (tag?: string) => {
    flushSync(() => choose(tag));
    if (!dialog.current?.open) return;

    dialog.current.close(picked);
    focusHeading();
  };

  const tagRow = (label: string, count: number, current: boolean, onClick: () => void) => (
    <button type="button" aria-current={current || undefined} onClick={onClick} className={tagRowLook}>
      <span className="min-w-0 flex-1 truncate text-left">{label}</span>
      <span className="font-normal text-faint tabular-nums">
        {count}
        <span className="sr-only">{count === 1 ? " note" : " notes"}</span>
      </span>
    </button>
  );

  return (
    <div className="flex h-full min-h-0 flex-col">
      {/* In the Mac app the buttons of the window lie here, and the room by them moves the window. */}
      <div className="flex h-15 flex-none items-center px-5 app:h-3 window-buttons:h-13">
        <Link to="/" className="text-2xl font-semibold tracking-tight whitespace-nowrap app:hidden">
          witt
        </Link>
      </div>

      {/* Relative, so that its sr-only texts scroll in it and do not stretch the page. */}
      <nav aria-label="Places and tags" className="scroll-list relative min-h-0 flex-1 overflow-y-auto overscroll-contain px-2 pb-3">
        {tagRow("All notes", notes.length, chosen.length === 0, () => pick())}
        {tags.length > 0 && (
          <>
            <h2 className="px-3 pt-3 pb-1 text-xs font-medium text-faint">Tags</h2>
            <ul>
              {tags.map((tag) => (
                <li key={tag}>{tagRow(nameOf(tag), uses.get(tag) ?? 0, chosen.includes(tag), () => pick(tag))}</li>
              ))}
            </ul>
          </>
        )}
      </nav>

      <div className="flex-none border-t border-border px-2 pt-2 pb-[max(env(safe-area-inset-bottom),0.75rem)]">
        <TrashLink />
        <UserMenu username={username} signOut={signOut} />
      </div>
    </div>
  );
}

const tagRowLook = `${row} text-muted hover:text-text aria-[current=true]:bg-selected aria-[current=true]:font-medium aria-[current=true]:text-text aria-[current=true]:forced-colors:border aria-[current=true]:forced-colors:border-current`;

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
