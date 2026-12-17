import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Link, Outlet, useNavigationType, useOutletContext, useParams } from "react-router";
import type { RevisionSummary } from "../api";
import { firstSeen } from "../caret";
import { cross, Icon } from "../components/icon";
import { Back, column, PageHeader, PageTitle } from "../components/page-header";
import { ToolbarButton } from "../components/ui/toolbar-button";
import { useWide } from "../hooks/use-desktop";
import { useHandOver } from "../hooks/use-handover";
import { useHistory } from "../loaders";
import { formatTime, groupByDay } from "../time";
import { Version, type HistoryContext } from "./revision";

/** A version of a note and, from lg up, all its versions in a column on the right. */
export function HistoryLayout() {
  const wide = useWide();
  const article = useRef<HTMLElement>(null);
  const { revision } = useParams();
  const [opened, setOpened] = useState(revision);
  if (revision && revision !== opened) setOpened(revision);

  return (
    <div className="flex flex-1">
      <div className="flex min-w-0 flex-1 flex-col">
        <Outlet context={{ article, opened } satisfies HistoryContext} />
      </div>
      {wide && <Panel article={article} />}
    </div>
  );
}

/** Below lg the versions have this screen; from lg up they are in the column already, so the note as it is now shows. */
export function History() {
  const { note } = useHistory();
  const { opened } = useOutletContext<HistoryContext>();

  if (useWide()) return <Version version={{ number: note.revision, title: note.title, content: note.content, createdAt: note.updatedAt }} />;

  return (
    <>
      <PageHeader title={`History: ${note.title}`} back={<Back to={`/notes/${note.id}`} label="Note" />} />
      <div className={`${column} flex flex-col gap-3 max-md:px-1`}>
        <div className="px-3">
          <PageTitle>History</PageTitle>
        </div>
        <Versions opened={opened} />
      </div>
    </>
  );
}

function Panel({ article }: { article: React.RefObject<HTMLElement | null> }) {
  const { note } = useHistory();
  const { revision } = useParams();
  const handOver = useHandOver();
  // Opened from the note, not with the page itself.
  const opened = useNavigationType() !== "POP";
  const panel = useRef<HTMLDivElement>(null);

  // An old version has another text, so a place in it says nothing about the note.
  const close = () => {
    const current = !revision || Number(revision) === note.revision;
    handOver(`/notes/${note.id}`, { fromHistory: true, place: current ? firstSeen(article.current) : undefined });
  };

  // The menu that opened the panel is gone, and the focus with it.
  const takeFocus = useEffectEvent(() => opened && panel.current!.querySelector<HTMLElement>("[aria-current=page]")?.focus());
  useEffect(() => void takeFocus(), []);

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    // The search and the menus close first.
    if (event.key !== "Escape" || event.isComposing || document.querySelector("dialog[open], :popover-open")) return;

    close();
  });

  useEffect(() => {
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    // Clips the panel while it slides in.
    <aside aria-label="History" className="sticky top-0 h-dvh w-72 flex-none overflow-clip">
      <div ref={panel} className={`flex h-full flex-col border-l border-border ${opened ? "history-panel" : ""}`}>
        <div className="flex h-15 flex-none items-center justify-between pr-3 pl-6">
          <h2 className="text-lg font-semibold tracking-tight">History</h2>
          <ToolbarButton label="Close" shortcut="Esc" onClick={close}>
            <Icon d={cross} />
          </ToolbarButton>
        </div>
        <div className="scroll-list min-h-0 flex-1 overflow-y-auto px-3 pt-1 pb-3">
          <Versions />
        </div>
      </div>
    </aside>
  );
}

/** Every version by the day it was made. What says most about it is the reason. `opened` is the version seen last. */
function Versions({ opened }: { opened?: string }) {
  const { note, revisions } = useHistory();
  const wide = useWide();
  const { revision } = useParams();
  const shown = revision ? Number(revision) : wide && note.revision;
  // Back from a version to the list below lg, its sitting is still unfolded.
  const unfolded = shown || Number(opened);

  return (
    <nav aria-label="Versions">
      {groupByDay(revisions).map(({ label, items }) => (
        <section key={label} className="mb-5">
          <h2 className="px-3 pb-1 text-sm font-medium text-faint pointer-fine:text-xs">{label}</h2>
          <ol className="grid grid-cols-1 gap-0.5">
            {sittings(items).map(([last, ...earlier]) => (
              // The first version of a sitting stays the same while the sitting goes on.
              <li key={(earlier.at(-1) ?? last).number}>
                <VersionLink of={last} shown={shown}>
                  <Reason of={last} times={earlier.length + 1} />
                </VersionLink>
                {earlier.length > 0 && [last, ...earlier].some(({ number }) => number === unfolded) && (
                  // Under the reason.
                  <ol aria-label="Earlier in this edit" className="mt-0.5 ml-13 grid grid-cols-1 gap-0.5 pointer-fine:ml-12">
                    {earlier.map((item) => (
                      <li key={item.number}>
                        <VersionLink of={item} shown={shown} />
                      </li>
                    ))}
                  </ol>
                )}
              </li>
            ))}
          </ol>
        </section>
      ))}
    </nav>
  );
}

type VersionLinkProps = { of: RevisionSummary; shown: number | false; children?: React.ReactNode };

function VersionLink({ of: { number, createdAt }, shown, children }: VersionLinkProps) {
  const { note } = useHistory();

  return (
    <Link
      to={`/notes/${note.id}/revisions/${number}`}
      // Beside the text, the next version opens where this one was read.
      preventScrollReset={useWide()}
      aria-current={number === shown ? "page" : undefined}
      className="flex items-baseline gap-3 rounded-md px-3 py-2.5 text-base hover:bg-selected/60 pointer-fine:py-1.5 pointer-fine:text-sm aria-[current=page]:bg-selected aria-[current=page]:forced-colors:border aria-[current=page]:forced-colors:border-current"
    >
      <time dateTime={createdAt} className="w-10 flex-none text-sm text-faint tabular-nums pointer-fine:w-9 pointer-fine:text-xs">
        {formatTime(createdAt)}
      </time>
      {children}
    </Link>
  );
}

function Reason({ of: { reason, source }, times }: { of: RevisionSummary; times: number }) {
  if (reason) return <span className="min-w-0 wrap-anywhere">{reason}</span>;

  return (
    <span className="text-faint">
      {source === "web" ? "Edited in the browser" : "No reason given"}
      {times > 1 && `, ${times}\u00a0times`}
    </span>
  );
}

const isPlainEdit = ({ source, reason }: RevisionSummary) => source === "web" && !reason;

/**
 * Cuts a list, newest first, into sittings. The page saves whenever the person looks away from it, so edits in the
 * browser less than half an hour apart are one sitting. Any other version is on its own.
 */
function sittings(items: RevisionSummary[]): RevisionSummary[][] {
  const result: RevisionSummary[][] = [];

  for (const item of items) {
    const next = result.at(-1)?.at(-1);
    const together = next && isPlainEdit(next) && isPlainEdit(item) && Date.parse(next.createdAt) - Date.parse(item.createdAt) < 30 * 60_000;

    if (together) result.at(-1)!.push(item);
    else result.push([item]);
  }

  return result;
}
