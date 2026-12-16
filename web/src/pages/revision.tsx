import { Link, useLoaderData, useLocation, useParams } from "react-router";
import type { loadRevision } from "../loaders";
import { Markdown } from "../components/markdown";
import { NoteMeta } from "../components/note-meta";
import { column, PageHeader } from "../components/page-header";
import { buttonClass } from "../components/ui/button";
import { formatDateTime } from "../relative-time";

/** A note as it was. It cannot be changed here. */
export function Revision() {
  const revision = useLoaderData<Awaited<ReturnType<typeof loadRevision>>>();
  const { id } = useParams();
  const { search } = useLocation();

  return (
    <>
      <PageHeader
        title={revision.title}
        actions={
          <Link to={{ pathname: `/notes/${id}/history`, search }} className={buttonClass("ghost")}>
            History
          </Link>
        }
      />
      <article className={column}>
        <div role="note" className="mb-6 rounded-md border border-border bg-surface px-4 py-3 text-sm">
          <p>
            Old revision: #{revision.number}, {formatDateTime(revision.createdAt)}
            {revision.reason && <span className="text-muted">. {revision.reason}</span>}
          </p>
          <Link to={{ pathname: `/notes/${id}`, search }} className="inline-flex min-h-11 items-center underline underline-offset-4 hover:text-muted pointer-fine:min-h-8">
            Back to the current note
          </Link>
        </div>
        <NoteMeta id={id!} slug={revision.slug} tags={revision.tags} time={revision.createdAt} />
        <Markdown text={revision.content} />
      </article>
    </>
  );
}
