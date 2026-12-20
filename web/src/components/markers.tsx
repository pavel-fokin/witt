import { useEffect, useEffectEvent, useId, useLayoutEffect, useRef, useState } from "react";
import { boxOf } from "../caret";
import type { Mark } from "../markers";
import { formatDateTime } from "../time";
import { Icon, pencil, scissors } from "./icon";
import { Markdown } from "./markdown";

/** A marker, in the coordinates of the article. Its icon is at `middle`, from its top. */
type Item = { mark: Mark; top: number; height: number; middle: number };

/** How tall the marker of a removal is. It lies in the space above or below the block that is next to the removal. */
const gapHeight = 12;

/** The middle of the first line of text in an element, or of what it has instead, such as a rule. */
function firstLine(element: HTMLElement): number {
  const line = boxOf(element, { char: 0 });
  if (line) return line.top + line.height / 2;

  const { top, height } = element.getBoundingClientRect();
  return top + Math.min(height / 2, 14);
}

/** Where the text has the elements that `remarkMarks` marked. */
function measure(article: HTMLElement): Item[] {
  const origin = article.getBoundingClientRect().top;
  const items: Item[] = [];
  let place: Item | undefined;

  for (const element of article.querySelectorAll<HTMLElement>("[data-mark], [data-removed-before], [data-removed-after]")) {
    // The code is inside the box of its block.
    const { top, bottom } = (element.closest("pre") ?? element).getBoundingClientRect();
    const { mark, removedBefore, removedAfter } = element.dataset;

    if (removedBefore) items.push({ mark: JSON.parse(removedBefore), top: top - origin - gapHeight, height: gapHeight, middle: gapHeight / 2 });
    if (removedAfter) items.push({ mark: JSON.parse(removedAfter), top: bottom - origin, height: gapHeight, middle: gapHeight / 2 });
    if (mark) items.push((place = { mark: JSON.parse(mark), top: top - origin, height: bottom - top, middle: firstLine(element) - top }));
    else if (mark === "" && place) place.height = bottom - origin - place.top;
  }

  return items;
}

/** The open card. It is by the part of the marker that was on screen: `shift` from its top, and `height` tall. */
type Active = { index: number; pinned: boolean; shift: number; height: number };

const names = { changed: "Changed", added: "Added", removed: "Text removed" };

type Props = {
  /** The text, whose elements tell what is marked. It fills the element that the markers are in. */
  article: React.RefObject<HTMLElement | null>;
  /** Set when a press closed a card, so that the click that follows it does not start an edit. */
  blocked: React.RefObject<boolean>;
};

/**
 * The markers in the margin of the text, and the card of the one that is open. They lie over the article and not in it, so
 * they take no place, and a press on them is not a press on the text.
 */
export function Markers({ article, blocked }: Props) {
  const cardId = useId();
  const card = useRef<HTMLDivElement>(null);
  const timer = useRef<number>(undefined);
  const group = useRef<HTMLDivElement>(null);
  const [items, setItems] = useState<Item[]>([]);
  // A card opened by a click or a tap is pinned. One opened by the pointer closes when it leaves.
  const [active, setActive] = useState<Active>();

  useLayoutEffect(() => {
    const update = () => setItems(measure(article.current!));
    update();
    // The text wraps differently when the window changes, and images come later. The article is as tall as
    // the window under a short text, so only the text itself tells.
    const observer = new ResizeObserver(update);
    observer.observe(article.current!.querySelector(".note-text")!);

    return () => observer.disconnect();
  }, [article]);

  useLayoutEffect(() => void card.current!.togglePopover(!!active), [active]);

  const wait = (action: () => void, ms: number) => {
    clearTimeout(timer.current);
    timer.current = setTimeout(action, ms);
  };
  const open = (index: number, pinned: boolean): Active => {
    const { top, bottom } = group.current!.children[index].getBoundingClientRect();
    // Under the page header. Not so tall that the card has no place below.
    const from = Math.max(top, 60);
    return { index, pinned, shift: from - top, height: Math.max(Math.min(bottom - from, innerHeight * 0.4), 0) };
  };
  const hover = (index: number) => wait(() => setActive((last) => (last?.pinned ? last : open(index, false))), 200);
  const leave = () => wait(() => setActive((last) => (last?.pinned ? last : undefined)), 150);
  const toggle = (index: number) => {
    clearTimeout(timer.current);
    setActive((last) => (last?.index === index && last.pinned ? undefined : open(index, true)));
  };
  useEffect(() => () => clearTimeout(timer.current), []);

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    if (event.key !== "Escape" || !active) return;

    setActive(undefined);
    // A card under the pointer did not take the focus from where it was.
    if (active.pinned) (group.current!.children[active.index] as HTMLElement).focus();
  });

  const onPress = useEffectEvent((event: PointerEvent) => {
    const target = event.target as Element;
    blocked.current = false;
    if (!active?.pinned || card.current!.contains(target) || group.current!.contains(target)) return;

    setActive(undefined);
    blocked.current = true;
  });

  useEffect(() => {
    document.addEventListener("keydown", onKey);
    // Before anything else sees the press, as the press closes the card and does no more.
    document.addEventListener("pointerdown", onPress, true);

    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onPress, true);
      // Nothing would end it.
      blocked.current = false;
    };
  }, [blocked]);

  const shown = active && items[active.index];

  return (
    <>
      <div ref={group} role="group" aria-label="Changes" className="pointer-events-none absolute inset-0">
        {items.map(({ mark: { kind, level, unread, createdAt }, top, height, middle }, index) => (
          <button
            key={index}
            type="button"
            className="change-marker"
            data-level={level}
            data-unread={unread || undefined}
            data-gap={kind === "removed" || undefined}
            aria-label={`${names[kind]}, ${formatDateTime(createdAt)}${unread ? ", new" : ""}`}
            aria-expanded={active?.index === index}
            aria-controls={cardId}
            style={{ top, height, "--middle": `${middle}px` } as React.CSSProperties}
            onPointerEnter={(event) => event.pointerType !== "touch" && hover(index)}
            onPointerLeave={leave}
            onClick={() => toggle(index)}
          >
            <Icon d={kind === "removed" ? scissors : pencil} className="" />
          </button>
        ))}
        {shown && shown.mark.kind !== "removed" && <div className="change-place" style={{ top: shown.top, height: shown.height }} />}
        {shown && <div className="change-anchor" style={{ top: shown.top + active.shift, height: active.height }} />}
      </div>
      <div
        ref={card}
        id={cardId}
        popover="manual"
        role="group"
        aria-label="Change"
        className="change-card"
        onPointerEnter={() => clearTimeout(timer.current)}
        onPointerLeave={leave}
      >
        {shown && <Card mark={shown.mark} />}
      </div>
    </>
  );
}

function Card({ mark }: { mark: Mark }) {
  return (
    <>
      <p className="font-medium">{mark.reason || <span className="text-muted">No reason given</span>}</p>
      <p className="mb-3 text-xs text-faint">{formatDateTime(mark.createdAt)}</p>
      {mark.kind === "added" ? (
        <p className="text-sm text-muted">This text was added.</p>
      ) : (
        <>
          <p className="mb-1 text-xs text-faint">{mark.kind === "removed" ? "Removed text" : "Before this change"}</p>
          <div className="text-sm">
            <Markdown text={mark.old} />
          </div>
        </>
      )}
    </>
  );
}
