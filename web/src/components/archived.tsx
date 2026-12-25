import { useRef, useState } from "react";
import { useRevalidator } from "react-router";
import { archiveNote, sayWhy, unarchiveNote, type Note } from "../api";
import { keepLoaded } from "../loaders";
import { archive, Icon } from "./icon";
import { buttonClass } from "./ui/button";

/** Archives a note or takes it out, and says what went wrong with `onError`. The note then comes anew from the loader, after `onDone`. */
export function useArchive({ id, archived }: Note, onDone: () => void, onError: (message: string) => void) {
  const revalidator = useRevalidator();
  const busy = useRef(false);

  const toggle = async () => {
    if (busy.current) return;

    busy.current = true;
    try {
      keepLoaded(await (archived ? unarchiveNote(id) : archiveNote(id)));
      onDone();
      await revalidator.revalidate();
    } catch (failure) {
      onError(sayWhy(failure, `The note was not ${archived ? "unarchived" : "archived"}.`));
    } finally {
      busy.current = false;
    }
  };

  return toggle;
}

/** Over the text of an archived note: that it is archived, and the way out. The bar goes then, and `returnFocus` takes the focus from it. */
export function ArchivedBar({ note, returnFocus }: { note: Note; returnFocus: () => void }) {
  const [error, setError] = useState<string>();
  const bar = useRef<HTMLDivElement>(null);
  const onDone = () => {
    setError(undefined);
    if (bar.current?.contains(document.activeElement)) returnFocus();
  };
  const toggle = useArchive(note, onDone, setError);

  return (
    <div ref={bar} className="mb-3 flex flex-wrap items-center gap-x-2 rounded-lg bg-surface py-1 pr-1 pl-3 text-sm text-muted">
      <Icon d={archive} />
      <span className="flex-1">Archived</span>
      {/* A press leaves the focus in the text that is edited. */}
      <button type="button" onMouseDown={(event) => event.preventDefault()} onClick={toggle} className={buttonClass("ghost")}>
        Unarchive
      </button>
      {error && (
        <p role="alert" className="basis-full pb-2 text-accent">
          {error}
        </p>
      )}
    </div>
  );
}

/** The mark of an archived note among others. */
export const ArchivedMark = () => <span className="flex-none rounded-sm bg-selected px-1.5 text-xs text-muted">Archived</span>;
