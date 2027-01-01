import { Link } from "react-router";
import { listColumn, PageHeader } from "../components/page-header";
import { PlaceHeading } from "../components/page-heading";
import { Count, countTags, mostUsed, nameOf } from "../components/tag-filter";
import type { Handover } from "../hooks/use-handover";
import { addressOf, untagged } from "../lists";
import { useRoot } from "../loaders";

/** All tags, each with the way to its notes, and over them the way to the notes without any. */
export function Tags() {
  const { notes } = useRoot();
  const uses = countTags(notes);
  const tags = mostUsed(uses);

  return (
    <>
      <PageHeader title="Tags" heading={<PlaceHeading>Tags</PlaceHeading>} />
      <div className={`${listColumn} px-1 pt-3 pb-16`}>
        {uses.has(untagged) && (
          <div className="mb-2 border-b border-border pb-2">
            <TagLink tag={untagged} count={uses.get(untagged)!} />
          </div>
        )}
        <ul aria-label="Tags">
          {tags.map((tag) => (
            <li key={tag}>
              <TagLink tag={tag} count={uses.get(tag)!} />
            </li>
          ))}
        </ul>
        {tags.length === 0 && (
          <p className="px-3 py-2 text-sm text-faint">
            No tags yet. Write #idea in a note or ask your agent to add it. Select #idea to see all notes with that tag.
          </p>
        )}
      </div>
    </>
  );
}

const TagLink = ({ tag, count }: { tag: string; count: number }) => (
  <Link
    to={addressOf([tag])}
    state={{ choice: "anew" } satisfies Handover}
    className="flex min-h-11 items-center gap-3 rounded-md px-3 py-2.5 text-base hover:bg-selected/60 active:bg-selected pointer-fine:min-h-9 pointer-fine:py-1.5"
  >
    <span className="min-w-0 flex-1 wrap-anywhere">
      {tag !== untagged && <span className="text-faint">#</span>}
      {nameOf(tag)}
    </span>
    <span className="flex-none text-sm text-faint tabular-nums">
      <Count count={count} />
    </span>
  </Link>
);
