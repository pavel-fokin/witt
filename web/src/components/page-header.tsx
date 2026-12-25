import { useContext } from "react";
import { Link, useNavigate, useNavigation } from "react-router";
import { useDesktop } from "../hooks/use-desktop";
import { useCameFrom, type NewNoteState } from "../hooks/use-handover";
import { useRoot } from "../loaders";
import { linkText } from "../note-links";
import { chevron, compose, Icon } from "./icon";
import { PanelButton, PanelContext } from "./panel";
import { useListName } from "./tag-filter";
import { buttonClass } from "./ui/button";
import { IconButton, wideIconClass } from "./ui/icon-button";

type Props = {
  /** Only names the tab. */
  title: string;
  /** On the left, after the button for the panel: the way back, or what the home page shows in its place. */
  back?: React.ReactNode;
  actions?: React.ReactNode;
  /** What can be done to the text. Over the text from md up, and as wide as the header lets it below. */
  tools?: React.ReactNode;
  /** The find bar. While there is one, it takes the whole header. */
  find?: React.ReactNode;
};

/** The bar at the top of every page, with what can be done to the page. */
export function PageHeader({ title, back = <WayBack />, actions, tools, find }: Props) {
  // With tools there are eight controls, too many for 44px each on a phone: the format buttons give way (see FormatBar),
  // and back and Done keep their size. At 320px the padding and the gaps do too.
  // From md up as much room is left of the tools as right of them, so that they lie over the text.
  const toolsLook = tools
    ? "max-[21rem]:pointer-coarse:gap-0.5 max-[21rem]:pointer-coarse:px-1 md:grid md:grid-cols-[minmax(max-content,1fr)_minmax(0,40rem)_minmax(max-content,1fr)]"
    : "";
  const desktop = useDesktop();
  const { docked } = useContext(PanelContext);

  return (
    // Without the dock this is the top left corner of the window. What lies over the text has the same room on the right, to stay over it.
    <header className={`@container sticky top-(--seen-top) z-10 flex h-15 items-center bg-bg ${docked ? "" : `window-buttons:pl-20 ${tools || find ? "window-buttons:md:pr-20" : ""}`} ${find ? "" : `gap-1 px-2 md:px-6 ${toolsLook}`}`}>
      <title>{`${title} · witt`}</title>
      {find || (
        <>
          {/* The back link keeps its size beside the tools. Without them it has what the actions leave, and a long name or heading gives way. */}
          <div className={`flex items-center gap-1 ${tools ? "" : "min-w-0 flex-1"}`}>
            {/* Below md an edit has no room for the button. */}
            {!docked && (desktop || !tools) && <PanelButton />}
            {back}
          </div>
          {tools && <div className="mx-auto flex w-full max-w-[40rem] items-center gap-1 max-[21rem]:pointer-coarse:gap-0.5">{tools}</div>}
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

/** A long label is cut, and in a container without room for a few letters of it only the arrow is seen. */
export function Back({ to, label, name, short, onClick }: BackProps) {
  return (
    <Link to={to} aria-label={name} onClick={onClick} className={`${buttonClass("ghost", short ? "icon" : "default")} ${short ? "" : "max-w-full pointer-coarse:min-w-11"}`}>
      <Icon d={chevron} className="size-4 rotate-180" />
      {/* Closer than the gap, as the icon has room of its own beside the arrow. */}
      <span className={short ? "sr-only" : "-ml-1 truncate @max-[5.5rem]:sr-only"}>{label}</span>
    </Link>
  );
}

/** The way back: to the note whose link opened this page or, without one, to the list, by its name if it has one. */
export function WayBack({ short }: { short?: boolean }) {
  const { notes } = useRoot();
  const from = useCameFrom();
  const navigate = useNavigate();
  const { state } = useNavigation();
  const listName = useListName() ?? "Notes";
  const source = notes.find((note) => note.id === from);
  const title = source && (linkText(source.title) || "Untitled");

  /** A real step back, to the same place in the note. A click for a new tab or window is left to the browser. */
  const stepBack = (event: React.MouseEvent) => {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;

    event.preventDefault();
    // A second press, before the note has loaded, would lead a step further.
    if (state === "idle") navigate(-1);
  };

  const link = title ? (
    <Back to={`/notes/${from}`} label={title} name={`Back to ${title}`} short={short} onClick={stepBack} />
  ) : (
    <Back to="/" label={listName} name={`Back to ${listName}`} short={short} />
  );
  if (short) return link;

  // As wide as the header leaves it, and never less than the arrow.
  return <div className="@container flex min-w-10 flex-1 pointer-coarse:min-w-11">{link}</div>;
}

/** The new note opens with `tags`, those chosen in the list. */
export function NewNoteLink({ tags }: NewNoteState) {
  return (
    <IconButton to="/new" state={{ tags } satisfies NewNoteState} label="New note" className={wideIconClass}>
      <Icon d={compose} />
    </IconButton>
  );
}

/** The column of a page's content: 640px of text from md up, centred in what the panel leaves. */
export const column = "mx-auto w-full max-w-[43rem] px-6 pt-3 pb-16";

/** The same column for the list of notes from md up: with the padding of a row, its text starts where that of a note does. */
export const listColumn = "w-full md:mx-auto md:max-w-[43rem] md:px-3";

/** The heading of a page that shows no note. */
export function PageTitle({ children }: { children: React.ReactNode }) {
  return <h1 className="text-2xl font-semibold tracking-tight">{children}</h1>;
}
