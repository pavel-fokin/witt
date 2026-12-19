import { NavLink } from "react-router";
import { useRoot } from "../loaders";
import { useChangedSinceRead } from "../seen";
import { groupByTime } from "../time";
import { TagFilter, useFilteredNotes } from "./tag-filter";

/** The notes by the time they changed, all or those with the chosen tags: rows in the column, or larger ones on a screen of their own. */
export function NoteList({ large = false }: { large?: boolean }) {
  const { notes } = useRoot();
  const found = useFilteredNotes();
  const isChanged = useChangedSinceRead();

  if (notes.length === 0) return <p className="px-3 py-2 text-sm text-faint">No notes yet</p>;

  return (
    <>
      <TagFilter found={found} large={large} />
      {found.length === 0 && <p className="px-3 py-2 text-sm text-faint">No notes match</p>}
      {groupByTime(found).map(({ label, items }) => (
        <section key={label} className="mb-5">
          <h2 className={large ? "px-3 pb-1.5 text-sm font-medium text-faint" : "px-3 pb-1 text-xs font-medium text-faint"}>{label}</h2>
          <ul>
            {items.map((note) => (
              <li key={note.id}>
                <NavLink to={`/notes/${note.id}`} title={note.title} className={large ? largeRow : row}>
                  <span className="min-w-0 flex-1 truncate">{note.title}</span>
                  {isChanged(note) && <ChangedDot />}
                </NavLink>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </>
  );
}

/** A note scrolled to lands below the row of the filter. */
const belowFilter = "scroll-mt-(--filter-height)";

const largeRow = `${belowFilter} flex h-12 items-center rounded-md px-3 text-base active:bg-selected`;

/** The open note is marked by background, text colour and weight. 16px on touch. */
const row =
  `${belowFilter} flex h-11 items-center rounded-md px-3 text-base text-muted hover:bg-selected/60 hover:text-text pointer-fine:h-8 pointer-fine:text-sm aria-[current=page]:bg-selected aria-[current=page]:font-medium aria-[current=page]:text-text aria-[current=page]:forced-colors:border aria-[current=page]:forced-colors:border-current`;

const ChangedDot = () => (
  <span title="Changed since you read it" className="ml-2 size-1.5 flex-none rounded-full bg-accent forced-colors:bg-[CanvasText]">
    <span className="sr-only">, changed since you read it</span>
  </span>
);
