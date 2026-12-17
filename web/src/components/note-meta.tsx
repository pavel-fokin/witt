import { useCopy } from "../hooks/use-copy";
import { formatDateTime } from "../time";

/** The time and id of a note, in one faint line. */
export function NoteMeta({ id, time }: { id: string; time?: string }) {
  const { copied, copy } = useCopy();

  return (
    <p className="mb-3 flex min-h-7 flex-wrap items-center gap-x-4 text-xs text-faint">
      {time && <time dateTime={time}>{formatDateTime(time)}</time>}
      {/* People paste ids to agents, so the id copies with one press. */}
      <button type="button" title="Copy the id" onClick={() => copy(id)} className="min-h-11 cursor-pointer font-mono hover:text-text pointer-fine:min-h-0">
        {copied ? "Copied" : id}
      </button>
    </p>
  );
}
