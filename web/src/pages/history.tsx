import { Link, Navigate, NavLink, Outlet, useRouteLoaderData } from "react-router";
import { Layout } from "../components/layout";
import { Back, PageHeader, PageTitle } from "../components/page-header";
import { chevron, Icon } from "../components/icon";
import { useDesktop } from "../hooks/use-desktop";
import { historyId, type loadHistory } from "../loaders";
import { formatDateTime } from "../time";

const sources = { web: "Browser", cli: "CLI", "": "" } as const;

export const useHistory = () => useRouteLoaderData<Awaited<ReturnType<typeof loadHistory>>>(historyId)!;

/** The versions of a note take the place of the list of notes. */
export function HistoryLayout() {
  const { note } = useHistory();

  return (
    <Layout
      aside={
        <div className="flex h-full flex-col gap-3 p-3">
          <Link to={`/notes/${note.id}`} className="flex h-11 items-center gap-2 rounded-md px-3 text-sm text-muted hover:bg-selected/60 hover:text-text pointer-fine:h-8">
            <Icon d={chevron} className="size-3.5 rotate-180" />
            Back to note
          </Link>
          <h1 className="px-3 text-lg font-semibold tracking-tight">History</h1>
          <div className="scroll-list -mx-1 min-h-0 flex-1 overflow-y-auto px-1">
            <Versions />
          </div>
        </div>
      }
    >
      <Outlet />
    </Layout>
  );
}

/** Below md the versions have this screen; from md up they are in the column already, so the newest one opens. */
export function History() {
  const { note, revisions } = useHistory();

  if (useDesktop()) return <Navigate to={`/notes/${note.id}/history/${revisions[0].number}`} replace />;

  return (
    <>
      <PageHeader title={`History: ${note.title}`} back={<Back to={`/notes/${note.id}`} label="Note" />} />
      <div className="flex flex-col gap-3 px-1 pt-2 pb-16">
        <div className="px-3">
          <PageTitle>History</PageTitle>
        </div>
        <Versions />
      </div>
    </>
  );
}

function Versions() {
  const { note, revisions } = useHistory();

  return (
    <nav aria-label="Versions">
      <ol className="grid grid-cols-1 gap-0.5">
        {revisions.map((revision) => (
          <li key={revision.number}>
            <NavLink
              to={`/notes/${note.id}/history/${revision.number}`}
              className="block rounded-md px-3 py-2.5 text-base text-muted hover:bg-selected/60 hover:text-text pointer-fine:py-2 pointer-fine:text-sm aria-[current=page]:bg-selected aria-[current=page]:text-text aria-[current=page]:forced-colors:border aria-[current=page]:forced-colors:border-current"
            >
              <span className="flex items-baseline justify-between gap-3">
                <time dateTime={revision.createdAt} className="font-medium">
                  {formatDateTime(revision.createdAt)}
                </time>
                <span className="flex-none text-xs text-faint">{sources[revision.source]}</span>
              </span>
              {revision.reason && <span className="mt-0.5 block text-sm wrap-anywhere text-faint pointer-fine:text-xs">{revision.reason}</span>}
            </NavLink>
          </li>
        ))}
      </ol>
    </nav>
  );
}
