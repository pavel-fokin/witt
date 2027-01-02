import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Link, Outlet, useNavigationType, useOutletContext, useParams } from "react-router";
import type { RevisionSummary } from "../api";
import { isAnotherPerson, nameOf } from "../author";
import { firstSeen } from "../caret";
import { chevron, cross, Icon } from "../components/icon";
import { Back, column, PageHeader, PageTitle } from "../components/page-header";
import { IconButton } from "../components/ui/icon-button";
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
        <Versions opened={Number(opened)} />
      </div>
    </>
  );
}

function Panel({ article }: { article: React.RefObject<HTMLElement | null> }) {
  const { note } = useHistory();
  // Without a number in the address, the note as it is now.
  const shown = Number(useParams().revision ?? note.revision);
  const handOver = useHandOver();
  // Opened from the note, not with the page itself.
  const opened = useNavigationType() !== "POP";
  const panel = useRef<HTMLDivElement>(null);

  // An old version has another text, so a place in it says nothing about the note.
  const close = () => handOver(`/notes/${note.id}`, { fromHistory: true, place: shown === note.revision ? firstSeen(article.current) : undefined });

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
          <IconButton label="Close" shortcut="Esc" onClick={close}>
            <Icon d={cross} />
          </IconButton>
        </div>
        <div className="scroll-list min-h-0 flex-1 overflow-y-auto px-3 pt-1 pb-3">
          <Versions shown={shown} />
        </div>
      </div>
    </aside>
  );
}

/** Every version by the day it was made. What says most about it is the reason. `shown` is the version beside the list, `opened` the one seen last. */
function Versions({ shown, opened = shown }: { shown?: number; opened?: number }) {
  const { revisions } = useHistory();

  return (
    <nav aria-label="Versions">
      {groupByDay(revisions).map(({ label, items }) => (
        <section key={label} className="mb-5">
          <h2 className="px-3 pb-1 text-sm font-medium text-faint pointer-fine:text-xs">{label}</h2>
          <ol className="grid grid-cols-1 gap-0.5">
            {sittings(items).map((versions) => (
              // The first version of a sitting stays the same while the sitting goes on.
              <li key={versions.at(-1)!.number}>
                <Sitting versions={versions} shown={shown} opened={opened} />
              </li>
            ))}
          </ol>
        </section>
      ))}
    </nav>
  );
}

const row =
  "flex w-full items-baseline gap-3 rounded-md px-3 py-2.5 text-left text-base hover:bg-selected/60 pointer-fine:py-1.5 pointer-fine:text-sm aria-[current=page]:bg-selected aria-[current=page]:forced-colors:border aria-[current=page]:forced-colors:border-current";

/** One version is a link to it. Several are folded into a row that shows and hides them. */
function Sitting({ versions, shown, opened }: { versions: RevisionSummary[]; shown?: number; opened?: number }) {
  const has = (wanted?: number) => versions.some(({ number }) => number === wanted);
  const [unfolded, setUnfolded] = useState(() => has(opened));
  const [last] = versions;

  if (versions.length === 1) {
    return (
      <VersionLink version={last} shown={shown}>
        <Summary of={last} />
      </VersionLink>
    );
  }

  return (
    <>
      {/* Folded, it stands for the version shown. */}
      <button type="button" aria-expanded={unfolded} onClick={() => setUnfolded(!unfolded)} className={`${row} cursor-pointer ${!unfolded && has(shown) ? "bg-selected" : ""}`}>
        <Time of={last} />
        <span className="min-w-0 flex-1 text-faint">
          {`Written in the browser, ${versions.length}\u00a0versions`}
          <Author of={last} />
        </span>
        <Icon d={chevron} className={`size-3.5 self-center text-faint ${unfolded ? "-rotate-90" : "rotate-90"}`} />
      </button>
      {unfolded && (
        // Under the text of the row.
        <ol className="mt-0.5 ml-13 grid grid-cols-1 gap-0.5 pointer-fine:ml-12">
          {versions.map((version) => (
            <li key={version.number}>
              <VersionLink version={version} shown={shown}>
                <Size of={version} />
              </VersionLink>
            </li>
          ))}
        </ol>
      )}
    </>
  );
}

function VersionLink({ version, shown, children }: { version: RevisionSummary; shown?: number; children: React.ReactNode }) {
  const { note } = useHistory();

  return (
    <Link
      to={`/notes/${note.id}/revisions/${version.number}`}
      // The version scrolls itself, at once to where it is read: iOS can miss the second of two scrolls in a row.
      preventScrollReset
      aria-current={version.number === shown ? "page" : undefined}
      className={row}
    >
      <Time of={version} />
      {children}
    </Link>
  );
}

const Time = ({ of: { createdAt } }: { of: RevisionSummary }) => (
  <time dateTime={createdAt} className="w-10 flex-none text-sm text-faint tabular-nums pointer-fine:w-9 pointer-fine:text-xs">
    {formatTime(createdAt)}
  </time>
);

/** Who made the version, if it was not the person. */
function Author({ of: version }: { of: RevisionSummary }) {
  if (version.actor.type !== "agent" && !version.person && !isAnotherPerson(version.actor)) return null;
  return <span className="block text-sm wrap-anywhere text-faint pointer-fine:text-xs">{nameOf(version)}</span>;
}

/** Why the version was made and who by. */
function Summary({ of: version }: { of: RevisionSummary }) {
  return (
    <span className="min-w-0">
      <Why of={version} />
      <Author of={version} />
    </span>
  );
}

/** The reason or, without one, what is known. */
function Why({ of: version }: { of: RevisionSummary }) {
  if (version.reason) return <span className="wrap-anywhere">{version.reason}</span>;
  if (version.number === 1) return <Size of={version} />;
  if (!isPlainEdit(version)) return <span className="text-faint">No reason given</span>;

  return (
    <span className="text-faint">
      Edited in the browser, <Size of={version} />
    </span>
  );
}

/** How much longer or shorter the text became. */
function Size({ of: { number, length } }: { of: RevisionSummary }) {
  const { revisions } = useHistory();
  const previous = revisions.find((revision) => revision.number === number - 1);
  if (!previous) return <span className="text-faint">Created</span>;

  const change = length - previous.length;
  const size = Math.abs(change);

  return (
    <span className="whitespace-nowrap text-faint">
      {change > 0 ? "+" : change < 0 ? "\u2212" : "\u00b1"}
      {size.toLocaleString("en")} {size === 1 ? "character" : "characters"}
    </span>
  );
}

const isPlainEdit = ({ source, reason }: RevisionSummary) => source === "web" && !reason;

/**
 * Cuts a list, newest first, into sittings. The page saves whenever the person looks away from it, so edits in the
 * browser less than half an hour apart are one sitting, if one person made them. Any other version is on its own.
 */
function sittings(items: RevisionSummary[]): RevisionSummary[][] {
  const result: RevisionSummary[][] = [];

  for (const item of items) {
    const next = result.at(-1)?.at(-1);
    const together = next && isPlainEdit(next) && isPlainEdit(item) && next.actor.id === item.actor.id && Date.parse(next.createdAt) - Date.parse(item.createdAt) < 30 * 60_000;

    if (together) result.at(-1)!.push(item);
    else result.push([item]);
  }

  return result;
}
