import { Link } from "react-router";
import type { NoteSummary } from "../api";
import { tagLine } from "../drafts";
import { isSharedList } from "../lists";
import { useChangedSinceRead } from "../seen";
import { isShared, sharingOf } from "../sharing";
import { groupByTime } from "../time";
import { Icon, people } from "./icon";
import { useCurrentView, useFilter, useFilteredNotes } from "./tag-filter";

/** The notes by the time they changed, all or those with the chosen tags. */
export function NoteList() {
  const found = useFilteredNotes();
  const current = useCurrentView();
  const isChanged = useChangedSinceRead();
  const { chosen } = useFilter();
  const empty = isSharedList(chosen) ? "No shared notes yet. To share a note, open its menu." : "No notes match";

  return (
    <>
      {found.length === 0 && (
        <p className="px-3 py-2 text-sm wrap-anywhere text-faint">
          {current ? `No notes yet. New notes in this view automatically get ${tagLine(current.tags)}.` : empty}
        </p>
      )}
      {groupByTime(found).map(({ label, items }) => (
        <section key={label} className="mb-5">
          <h2 className="px-3 pb-1.5 text-sm font-medium text-faint">{label}</h2>
          <ul>
            {items.map((note) => (
              <li key={note.id}>
                <Link to={`/notes/${note.id}`} title={note.title} className={row}>
                  <span className="line-clamp-2 min-w-0 flex-1 wrap-anywhere">{note.title}</span>
                  {isShared(note) && <With note={note} />}
                  {isChanged(note) && <ChangedDot />}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </>
  );
}

/** With a mouse the rows are closer, but the text is as large as on touch. */
const row =
  "flex min-h-11 items-center rounded-md px-3 py-2.5 text-base hover:bg-selected/60 active:bg-selected pointer-fine:min-h-9 pointer-fine:py-1.5";

/** Who shares the note, or with whom it is shared. */
const With = ({ note }: { note: NoteSummary }) => (
  <span title={sharingOf(note)} className="ml-3 flex max-w-28 flex-none items-center gap-1 text-sm text-faint pointer-fine:text-xs">
    <Icon d={people} className="size-3.5" />
    <span aria-hidden className="truncate">
      {note.sharedBy ?? note.sharedWith!.join(", ")}
    </span>
    <span className="sr-only">, {sharingOf(note)}</span>
  </span>
);

const ChangedDot = () => (
  <span title="New changes" className="ml-2 size-1.5 flex-none rounded-full bg-accent forced-colors:bg-[CanvasText]">
    <span className="sr-only">, new changes</span>
  </span>
);
