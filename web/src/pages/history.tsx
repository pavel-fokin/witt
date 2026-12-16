import { Link, useLoaderData, useLocation } from "react-router";
import type { RevisionSummary } from "../api";
import type { loadHistory } from "../loaders";
import { column, PageHeader, PageTitle } from "../components/page-header";
import { buttonClass } from "../components/ui/button";
import { formatDateTime } from "../time";

const sources = { web: "in the browser", cli: "with the CLI", "": "" } as const;

const details = (revision: RevisionSummary) => [revision.reason, sources[revision.source]].filter(Boolean).join(" · ");

export function History() {
  const { note, revisions } = useLoaderData<Awaited<ReturnType<typeof loadHistory>>>();
  const { search } = useLocation();

  return (
    <>
      <PageHeader
        title={`History: ${note.title}`}
        actions={
          <Link to={{ pathname: `/notes/${note.id}`, search }} className={buttonClass("ghost")}>
            Back to note
          </Link>
        }
      />
      <div className={`${column} flex flex-col gap-4`}>
        <PageTitle>History</PageTitle>
        <ol className="grid grid-cols-1 gap-0.5">
          {revisions.map((revision) => (
            <li key={revision.number}>
              <Link
                to={{ pathname: `/notes/${note.id}/history/${revision.number}`, search }}
                className="flex min-h-11 items-baseline gap-4 rounded-md px-3 py-2 hover:bg-border/50 pointer-fine:min-h-8"
              >
                <span className="w-8 flex-none font-mono text-sm text-muted">#{revision.number}</span>
                <span className="min-w-0 flex-1">
                  <time dateTime={revision.createdAt} className="block text-sm">
                    {formatDateTime(revision.createdAt)}
                  </time>
                  {details(revision) && <span className="block text-sm text-muted">{details(revision)}</span>}
                </span>
              </Link>
            </li>
          ))}
        </ol>
      </div>
    </>
  );
}
