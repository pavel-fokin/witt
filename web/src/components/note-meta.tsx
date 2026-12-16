import { useCopy } from "../hooks/use-copy";
import { formatDateTime, relativeTime } from "../relative-time";

/** The id, slug, tags and time of a note, in one faint line. */
export function NoteMeta({ id, slug, tags, time }: { id: string; slug: string; tags: string[]; time: string }) {
  const { copied, copy } = useCopy();

  return (
    <p className="mb-8 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-faint">
      {/* People paste ids to agents, so the id copies with one press. */}
      <button type="button" title="Copy the id" onClick={() => copy(id)} className="min-h-11 cursor-pointer font-mono hover:text-text pointer-fine:min-h-0">
        {copied ? "Copied" : id}
      </button>
      {slug && <span className="font-mono">{slug}</span>}
      {tags.length > 0 && <span>{tags.join(", ")}</span>}
      <time dateTime={time} title={formatDateTime(time)}>
        {relativeTime(time)}
      </time>
    </p>
  );
}
