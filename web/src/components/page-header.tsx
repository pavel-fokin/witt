import { useContext } from "react";
import { Link, useNavigate, useNavigation } from "react-router";
import { useDesktop, usePhone } from "../hooks/use-desktop";
import { useCameFrom, type NewNoteState } from "../hooks/use-handover";
import { useRoot } from "../loaders";
import { linkText } from "../note-links";
import { chevron, compose, Icon } from "./icon";
import { openKeyboard } from "./keyboard-field";
import { PanelButton, PanelContext } from "./panel";
import { isSearchKept } from "./search";
import { useListAddress, useListName } from "./tag-filter";
import { buttonClass } from "./ui/button";
import { IconButton, headerIconClass } from "./ui/icon-button";

type Props = {
  /** Only names the tab. */
  title: string;
  /** On the left, after the button for the panel, and on a phone before it. Below md there is none beside the tools. */
  back?: React.ReactNode;
  /** What a page that the panel leads to shows in place of the way back. */
  heading?: React.ReactNode;
  actions?: React.ReactNode;
  /** What can be done to the text. Over the text from md up, and as wide as the header lets it below. */
  tools?: React.ReactNode;
  /** The find bar. While there is one, it takes the whole header. */
  find?: React.ReactNode;
  /** For a text that is only read: it fades out under the header. Else it is cut there, and all of it that is seen is plain to read. */
  fade?: boolean;
};

/** The bar at the top of every page, with what can be done to the page. */
export function PageHeader({ title, back, heading, actions, tools, find, fade }: Props) {
  // From md up as much room is left of the tools as right of them, so that they lie over the text.
  const toolsLook = tools ? "md:grid md:gap-3 md:grid-cols-[minmax(max-content,1fr)_minmax(0,40rem)_minmax(max-content,1fr)]" : "";
  const desktop = useDesktop();
  const { docked } = useContext(PanelContext);
  const phone = usePhone();
  const wayBack = back ?? <WayBack short={phone} />;
  // In the corner of a phone, where it is looked for.
  const backFirst = phone && !heading;

  return (
    // Without the dock this is the top left corner of the window. What lies over the text has the same room on the right, to stay over it.
    <header className={`@container sticky top-(--seen-top) z-10 flex items-center bg-bg ${fade && !find ? "fading-header" : "h-15"} ${docked ? "" : `window-buttons:pl-20 ${tools || find ? "window-buttons:md:pr-20" : ""}`} ${find ? "" : `gap-1 px-2 md:px-6 ${toolsLook}`}`}>
      <title>{`${title} · witt`}</title>
      {find || (
        <>
          {/* Below md the tools of an edit take the whole header. From md up the back link keeps its size beside them. Without tools it has what the actions leave, and a long name or heading gives way. */}
          {(desktop || !tools) && (
            <div className={`flex items-center gap-1 ${tools ? "" : "min-w-0 flex-1"}`}>
              {backFirst && wayBack}
              {!docked && <PanelButton />}
              {!backFirst && (heading ?? wayBack)}
            </div>
          )}
          {tools && <div className="mx-auto flex w-full max-w-[40rem] items-center gap-1">{tools}</div>}
          {actions && <div className="ml-auto flex items-center gap-1">{actions}</div>}
        </>
      )}
    </header>
  );
}

type BackProps = {
  to: string;
  label: string;
  /** The name for screen readers, where it says more than the label. */
  name?: string;
  /** Leaves only the arrow to see. */
  short?: boolean;
  onClick?: (event: React.MouseEvent) => void;
};

/** A long label is cut. In the header of a phone, and in a container without room for a few letters of it, only the arrow is seen. */
export function Back({ to, label, name, short, onClick }: BackProps) {
  return (
    <Link to={to} aria-label={name} onClick={onClick} className={`${buttonClass("ghost")} pointer-coarse:min-w-11 max-md:pointer-coarse:in-[header]:px-0 pointer-coarse:in-[header]:[&>svg]:size-6! ${short ? "" : "max-w-full"}`}>
      <Icon d={chevron} className="size-4 rotate-180" />
      {/* Closer than the gap, as the icon has room of its own beside the arrow. */}
      <span className={short ? "sr-only" : "-ml-1 truncate @max-[5.5rem]:sr-only max-md:pointer-coarse:in-[header]:sr-only"}>{label}</span>
    </Link>
  );
}

/** The way back: to the note whose link opened this page, to the search that found it, to the archive or, without them, to the list, by its name if it has one. */
export function WayBack({ short }: { short?: boolean }) {
  const { all } = useRoot();
  const { from, search, archive } = useCameFrom();
  const navigate = useNavigate();
  const { state } = useNavigation();
  const listName = useListName() ?? "Notes";
  const list = useListAddress();
  const source = all.find((note) => note.id === from);
  const title = source && (linkText(source.title) || "Untitled");

  /** A real step back, to the same place in the note, in what the search found or in the archive. A click for a new tab or window is left to the browser. */
  const stepBack = (event: React.MouseEvent) => {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;

    event.preventDefault();
    // A second press, before the note has loaded, would lead a step further.
    if (state === "idle") navigate(-1);
  };

  const link = title ? (
    <Back to={`/notes/${from}`} label={title} name={`Back to ${title}`} short={short} onClick={stepBack} />
  ) : isSearchKept(search) ? (
    <Back to="/" label="Search" name="Back to search" short={short} onClick={stepBack} />
  ) : archive ? (
    <Back to="/archive" label="Archive" name="Back to archive" short={short} onClick={stepBack} />
  ) : (
    <Back to={list} label={listName} name={`Back to ${listName}`} short={short} />
  );
  if (short) return link;

  // As wide as the header leaves it, and never less than the arrow.
  return <div className="@container flex min-w-10 flex-1 pointer-coarse:min-w-11">{link}</div>;
}

/** The new note opens with `tags`, those chosen in the list. */
export function NewNoteLink({ tags }: NewNoteState) {
  return (
    <IconButton to="/new" state={{ tags } satisfies NewNoteState} label="New note" onClick={openKeyboard} className={headerIconClass}>
      <Icon d={compose} />
    </IconButton>
  );
}

/** The column of a page's content: 640px of text from md up, centred in what the panel leaves. */
export const column = "mx-auto w-full max-w-[43rem] px-6 pt-3 pb-16";

/** The same column for the list of notes from md up: with the padding of a row, its text starts where that of a note does. */
export const listColumn = "w-full md:mx-auto md:max-w-[43rem] md:px-3";

/** The large heading in the content of a page, where there is no note to show. */
export function PageTitle({ children }: { children: React.ReactNode }) {
  return <h1 className="text-2xl font-semibold tracking-tight">{children}</h1>;
}
