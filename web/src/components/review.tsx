import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import type { Place } from "../agent-changes";
import { nameOf } from "../author";
import { formatDateTime } from "../time";
import { chevron, cross, Icon } from "./icon";
import { buttonClass } from "./ui/button";
import { IconButton, wideIconClass } from "./ui/icon-button";

type ButtonProps = {
  ref: React.Ref<HTMLButtonElement>;
  count: number;
  unread: boolean;
  open: boolean;
  /** The id of the panel. */
  controls: string;
  onClick: () => void;
};

/** How many places others changed, which opens and closes the review of them. */
export function ReviewButton({ ref, count, unread, open, controls, onClick }: ButtonProps) {
  return (
    <button
      ref={ref}
      type="button"
      aria-expanded={open}
      aria-controls={open ? controls : undefined}
      data-unread={unread || undefined}
      onClick={onClick}
      // The dot is a border, which forced colors keep. The text stays small on touch too: the header has little room.
      className={`${buttonClass("ghost")} text-sm! tabular-nums aria-expanded:bg-selected aria-expanded:text-text data-unread:font-medium data-unread:text-accent data-unread:before:rounded-full data-unread:before:border-3 data-unread:before:border-current`}
    >
      {/* In a narrow header a count of three digits leaves the word only to screen readers. */}
      <span>
        {count} <span className={count >= 100 ? "@max-[20rem]:sr-only" : undefined}>{count === 1 ? "change" : "changes"}</span>
      </span>
      {unread && <span className="sr-only">, new</span>}
    </button>
  );
}

const marked = (article: HTMLElement, place: number) => [...article.querySelectorAll(`[data-place="${place}"]`)];

/** Scrolls to a place if it is not in sight between the page header and the panel. */
function reveal(article: HTMLElement, place: number, panel: HTMLElement) {
  const all = marked(article, place);
  // What is marked in a block, and the block itself only if nothing is.
  const within = all.filter((element) => element.matches("ins, del, [data-box]"));
  const boxes = (within.length ? within : all).map((element) => element.getBoundingClientRect());
  if (!boxes.length) return;

  const top = Math.min(...boxes.map((box) => box.top));
  const bottom = Math.max(...boxes.map((box) => box.bottom));
  // Where the panel is once it is in: its entrance does not move `offsetTop`.
  const header = 60;
  const end = panel.offsetTop;
  if ((top >= header && bottom <= end) || (top <= header && bottom >= end)) return;

  const smooth = !matchMedia("(prefers-reduced-motion: reduce)").matches;
  window.scrollBy({ top: top - Math.max(80, (end - (bottom - top)) * 0.4), behavior: smooth ? "smooth" : "auto" });
}

/** The blocks of the note as it is now, without the old text of a review. */
function blocksOf(article: HTMLElement) {
  return [...article.querySelectorAll("p, li, pre, table, h1, h2, h3, h4, h5, h6")]
    .filter((element) => !element.closest("[data-old]"))
    .map((element) => {
      const copy = element.cloneNode(true) as Element;
      copy.querySelectorAll("[data-old]").forEach((old) => old.remove());
      return { element, text: copy.textContent };
    });
}

/**
 * Remembers where the blocks on screen are, before another text takes the place of this one. The function it returns
 * puts the first of them that is still there back where it was.
 */
export function holdLines(article: HTMLElement) {
  const seen = blocksOf(article)
    .map(({ element, text }, index) => ({ text, index, box: element.getBoundingClientRect() }))
    .filter(({ box }) => box.bottom > 60 && box.top < innerHeight);

  return () => {
    const now = blocksOf(article);
    for (const { text, index, box } of seen) {
      // Of several with the same text, the nearest by its number.
      const [same] = now.flatMap((block, at) => (block.text === text ? [{ ...block, at }] : [])).sort((a, b) => Math.abs(a.at - index) - Math.abs(b.at - index));
      if (!same) continue;

      window.scrollBy(0, same.element.getBoundingClientRect().top - box.top);
      return;
    }
  };
}

/** The first place of the latest change, which is what the person has most likely come for. */
const newest = (places: Place[]) => places.reduce((found, place, index) => (place.by.number > places[found].by.number ? index : found), 0);

const kind = ({ length, old }: Place) => (!length ? "removed" : old.length ? "changed" : "added");

type PanelProps = {
  id: string;
  /** The text with the places marked. */
  article: React.RefObject<HTMLElement | null>;
  places: Place[];
  /** Whether the find bar is open, which then takes Escape first. */
  finding: boolean;
  onCloseFind: () => void;
  onClose: () => void;
};

/**
 * The panel at the bottom of a review: why the current change was made, by whom and when, and the way to the others. It
 * marks the current one in the text, and after it in the page it leaves as much room as it covers.
 */
export function ReviewPanel({ id, article, places, finding, onCloseFind, onClose }: PanelProps) {
  const panel = useRef<HTMLElement>(null);
  const room = useRef<HTMLDivElement>(null);
  // The place is kept by its id, as more can come before it, and by its number for when it is gone.
  const [{ at, last }, setCurrent] = useState(() => {
    const first = newest(places);
    return { at: places[first].id, last: first };
  });
  const found = places.findIndex((place) => place.id === at);
  const index = found >= 0 ? found : Math.min(last, places.length - 1);
  const { by } = places[index];
  // Set by the opening and by a step: the page goes to the place then, and not when more changes come.
  const go = useRef(true);

  useLayoutEffect(() => panel.current!.focus({ preventScroll: true }), []);

  useLayoutEffect(() => {
    const fit = () => (room.current!.style.height = `${panel.current!.offsetHeight}px`);
    fit();
    const observer = new ResizeObserver(fit);
    observer.observe(panel.current!);
    return () => observer.disconnect();
  }, []);

  useLayoutEffect(() => {
    const text = article.current!;
    marked(text, index).forEach((element) => element.setAttribute("data-current", ""));
    // React keeps elements for the next text, and does not know of this attribute.
    return () => text.querySelectorAll("[data-current]").forEach((element) => element.removeAttribute("data-current"));
  }, [article, places, index]);

  // After the page has put back the line that was looked at, which it does in a layout effect.
  useEffect(() => {
    if (go.current) reveal(article.current!, index, panel.current!);
    go.current = false;
  });

  const step = (by: number) => {
    const next = (index + by + places.length) % places.length;
    go.current = true;
    setCurrent({ at: places[next].id, last: next });
  };

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    if (event.key !== "Escape" || event.isComposing || event.defaultPrevented || document.querySelector("dialog[open], [popover=auto]:popover-open")) return;

    event.preventDefault();
    if (finding) onCloseFind();
    else onClose();
  });

  useEffect(() => {
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    <>
      <div ref={room} aria-hidden />
      <aside ref={panel} id={id} aria-label="Changes" tabIndex={-1} className="review-panel">
        <div className="max-h-[30dvh] min-w-0 flex-1 overflow-y-auto pr-4 wrap-break-word">
          <p className={`text-base leading-snug font-medium ${by.reason ? "" : "text-muted"}`}>{by.reason || "No reason given"}</p>
          <p className="text-xs text-faint">
            {nameOf(by.actor)} · {formatDateTime(by.createdAt)}
          </p>
        </div>
        {/* The lowest row on a phone, so the buttons stay in place when the reason wraps. */}
        <div className="flex flex-none items-center">
          <p role="status" className="mr-auto text-sm whitespace-nowrap text-faint tabular-nums md:mr-3">
            {index + 1} of {places.length}
            <span className="sr-only">, {kind(places[index])}</span>
          </p>
          {places.length > 1 && (
            <>
              <IconButton label="Previous change" onClick={() => step(-1)} up className={wideIconClass}>
                <Icon d={chevron} className="size-4 -rotate-90" />
              </IconButton>
              <IconButton label="Next change" onClick={() => step(1)} up className={wideIconClass}>
                <Icon d={chevron} className="size-4 rotate-90" />
              </IconButton>
            </>
          )}
          <IconButton label="Close changes" hint="Close" onClick={onClose} up className={wideIconClass}>
            <Icon d={cross} />
          </IconButton>
        </div>
      </aside>
    </>
  );
}
