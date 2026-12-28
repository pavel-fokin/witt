import { NoteRow } from "../components/note-list";
import { column, PageHeader } from "../components/page-header";
import { PlaceHeading } from "../components/page-heading";
import { useDesktop } from "../hooks/use-desktop";
import { useRoot } from "../loaders";
import { useChangedSinceRead } from "../seen";

/** The archived notes, the most recently archived first. */
export function Archive() {
  const { archived } = useRoot();
  const desktop = useDesktop();
  const isChanged = useChangedSinceRead();

  return (
    <>
      <PageHeader title="Archive" heading={<PlaceHeading>Archive</PlaceHeading>} />
      <div className={`${column} flex flex-col gap-3`}>
        <p className="text-sm text-faint">Archived notes are not in the lists. Search finds them, after the others.</p>
        {archived.length === 0 ? (
          <p className="text-muted">No archived notes.</p>
        ) : (
          <ul className="-mx-3">
            {archived.map((note) => (
              <NoteRow key={note.id} note={note} changed={isChanged(note)} large={!desktop} state={{ archive: true }} />
            ))}
          </ul>
        )}
      </div>
    </>
  );
}
