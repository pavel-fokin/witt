import { Link } from "react-router";
import type { NoteSummary } from "../api";
import type { LinkState } from "../hooks/use-handover";
import { useChangedSinceRead } from "../seen";
import { groupByTime } from "../time";
import { useFilteredNotes } from "./tag-filter";

/** The notes by the time they changed, all or those with the chosen tags. */
export function NoteList() {
  const found = useFilteredNotes();
  const isChanged = useChangedSinceRead();

  return (
    <>
      {found.length === 0 && <p className="px-3 py-2 text-sm text-faint">No notes match</p>}
      {groupByTime(found).map(({ label, items }) => (
        <section key={label} className="mb-5">
          <h2 className="px-3 pb-1.5 text-sm font-medium text-faint">{label}</h2>
          <ul>
            {items.map((note) => (
              <NoteRow key={note.id} note={note} changed={isChanged(note)} />
            ))}
          </ul>
        </section>
      ))}
    </>
  );
}

export function NoteRow({ note, changed, state }: { note: NoteSummary; changed: boolean; state?: LinkState }) {
  return (
    <li>
      <Link to={`/notes/${note.id}`} state={state} title={note.title} className={row}>
        <span className="line-clamp-2 min-w-0 flex-1 wrap-anywhere">{note.title}</span>
        {changed && <ChangedDot />}
      </Link>
    </li>
  );
}

/** With a mouse the rows are closer, but the text is as large as on touch. */
const row =
  "flex min-h-11 items-center rounded-md px-3 py-2.5 text-base hover:bg-selected/60 active:bg-selected pointer-fine:min-h-9 pointer-fine:py-1.5";

const ChangedDot = () => (
  <span title="New changes" className="ml-2 size-1.5 flex-none rounded-full bg-accent forced-colors:bg-[CanvasText]">
    <span className="sr-only">, new changes</span>
  </span>
);
