import { useEffect, useEffectEvent, useRef } from "react";
import { Link, Outlet, useNavigationType, useParams } from "react-router";
import type { RevisionSummary } from "../api";
import { firstSeen } from "../caret";
import { cross, Icon } from "../components/icon";
import { Back, column, PageHeader, PageTitle } from "../components/page-header";
import { ToolbarButton } from "../components/ui/toolbar-button";
import { useWide } from "../hooks/use-desktop";
import { useHandOver } from "../hooks/use-handover";
import { useHistory } from "../loaders";
import { formatTime, groupByDay } from "../time";
import { Version } from "./revision";

/** A version of a note and, from lg up, all its versions in a column on the right. */
export function HistoryLayout() {
  const wide = useWide();
  const article = useRef<HTMLElement>(null);

  return (
    <div className="flex flex-1">
      <div className="flex min-w-0 flex-1 flex-col">
        <Outlet context={article} />
      </div>
      {wide && <Panel article={article} />}
    </div>
  );
}

/** Below lg the versions have this screen; from lg up they are in the column already, so the note as it is now shows. */
export function History() {
  const { note } = useHistory();

  if (useWide()) return <Version version={{ number: note.revision, title: note.title, content: note.content, createdAt: note.updatedAt }} />;

  return (
    <>
      <PageHeader title={`History: ${note.title}`} back={<Back to={`/notes/${note.id}`} label="Note" />} />
      <div className={`${column} flex flex-col gap-3 max-md:px-1`}>
        <div className="px-3">
          <PageTitle>History</PageTitle>
        </div>
        <Versions />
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

/** Every version by the day it was made. What says most about it is the reason. */
function Versions() {
  const { note, revisions } = useHistory();
  const wide = useWide();
  const { revision } = useParams();
  const shown = revision ? Number(revision) : wide && note.revision;

  return (
    <nav aria-label="Versions">
      {groupByDay(revisions).map(({ label, items }) => (
        <section key={label} className="mb-5">
          <h2 className="px-3 pb-1 text-sm font-medium text-faint pointer-fine:text-xs">{label}</h2>
          <ol className="grid grid-cols-1 gap-0.5">
            {items.map((item) => (
              <li key={item.number}>
                <Link
                  to={`/notes/${note.id}/revisions/${item.number}`}
                  // Beside the text, the next version opens where this one was read.
                  preventScrollReset={wide}
                  aria-current={item.number === shown ? "page" : undefined}
                  className="flex items-baseline gap-3 rounded-md px-3 py-2.5 text-base hover:bg-selected/60 pointer-fine:py-1.5 pointer-fine:text-sm aria-[current=page]:bg-selected aria-[current=page]:forced-colors:border aria-[current=page]:forced-colors:border-current"
                >
                  <time dateTime={item.createdAt} className="flex-none text-sm text-faint tabular-nums pointer-fine:text-xs">
                    {formatTime(item.createdAt)}
                  </time>
                  <Reason of={item} />
                </Link>
              </li>
            ))}
          </ol>
        </section>
      ))}
    </nav>
  );
}

function Reason({ of: { reason, source } }: { of: RevisionSummary }) {
  if (reason) return <span className="min-w-0 wrap-anywhere">{reason}</span>;

  return <span className="text-faint">{source === "web" ? "Edited in the browser" : "No reason given"}</span>;
}
