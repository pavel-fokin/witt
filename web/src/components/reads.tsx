import { useEffect, useId, useState } from "react";
import { getReads, type Note, type ReadCount } from "../api";
import { formatDateTime } from "../time";
import { eye, Icon } from "./icon";

/** The person, an agent by its name, or what is known of one that gave none. */
function nameOf({ actor }: ReadCount): string {
  if (actor.type === "user") return "You";
  if (actor.id) return actor.id;

  // Only a program that uses the API is an agent without a name.
  return actor.type === "agent" ? "API" : "Unknown";
}

/**
 * Under the text of a note: how often it was read, and on a press by whom and when last. A note that nobody read has
 * nothing here. It is loaded again with every `note`, and without an answer the last one stays.
 */
export function Reads({ note }: { note: Note }) {
  const [reads, setReads] = useState<ReadCount[]>([]);
  const id = useId();

  useEffect(() => {
    const request = new AbortController();
    // An answer that the next load has cut off comes as nothing.
    getReads(note.id, request.signal).then(
      (answer) => answer && setReads(answer),
      () => {},
    );
    return () => request.abort();
  }, [note]);

  if (reads.length === 0) return null;

  const total = reads.reduce((sum, { count }) => sum + count, 0);

  return (
    <>
      <button
        type="button"
        popoverTarget={id}
        className="mt-4 inline-flex cursor-pointer items-center gap-1.5 rounded-md py-2.5 text-sm text-faint tabular-nums hover:text-text pointer-fine:py-1 pointer-fine:text-xs"
      >
        <Icon d={eye} />
        {total} {total === 1 ? "read" : "reads"}
      </button>
      {/* Under the button, or over it where there is no room. Without anchor positioning, in the middle of the screen. */}
      <div
        id={id}
        popover="auto"
        className="m-auto rounded-md border border-border bg-surface px-3 py-1.5 text-text supports-[position-area:bottom]:inset-auto supports-[position-area:bottom]:mx-0 supports-[position-area:bottom]:my-1 supports-[position-area:bottom]:[position-area:bottom_span-right] supports-[position-area:bottom]:[position-try-fallbacks:flip-block]"
      >
        <table className="text-sm tabular-nums pointer-fine:text-xs">
          <caption className="sr-only">Who read this note</caption>
          <thead className="sr-only">
            <tr>
              <th>Reader</th>
              <th>Reads</th>
              <th>Last read</th>
            </tr>
          </thead>
          <tbody>
            {reads.map((read) => (
              <tr key={`${read.actor.type} ${read.actor.id ?? ""}`}>
                <td className="max-w-32 truncate py-1">{nameOf(read)}</td>
                <td className="px-4 py-1 text-right">{read.count}</td>
                <td className="py-1 text-right whitespace-nowrap text-faint">
                  <time dateTime={read.lastAt}>{formatDateTime(read.lastAt)}</time>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
