import { useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { findText, firstBelow, markMatches, showMatch } from "../find";
import { isMac, useShortcut } from "../hooks/use-shortcut";
import { chevron, cross, Icon } from "./icon";
import { IconButton, headerIconClass } from "./ui/icon-button";

/** The Mac app and the Home Screen app of a phone have no find of their own. In a browser ⌘F is left to it. */
const ownShortcut = location.protocol === "wails:" || matchMedia("(display-mode: standalone)").matches;

/** The keys to show by "Find in note", where they are ours. */
export const findShortcut = ownShortcut ? (isMac ? "⌘F" : "Ctrl+F") : undefined;

/** Whether the bar is open, and how to open and close it. Where there is nothing to find in, ⌘F is left alone. */
export function useFind(searchable = true) {
  const [finding, setFinding] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const open = () => {
    // At once, as iOS shows the keyboard only for a focus given while the press is handled.
    flushSync(() => setFinding(true));
    input.current!.focus({ preventScroll: true });
    input.current!.select();
  };
  const close = () => flushSync(() => setFinding(false));

  useShortcut("f", open, () => searchable && ownShortcut && !document.querySelector("dialog[open]"));

  return { finding, input, open, close };
}

type Props = {
  /** The element with the text to search. */
  text: React.RefObject<HTMLElement | null>;
  input: React.RefObject<HTMLInputElement | null>;
  /** What to find at first. */
  initial?: string;
  /** Gets the current match, if there is one. */
  onClose: (match?: Range) => void;
};

/** Finds in the note as the query is typed. Takes the place of what the page header holds. */
export function FindBar({ text, input, initial = "", onClose }: Props) {
  const [query, setQuery] = useState(initial);
  const [{ matches, current }, setFound] = useState<{ matches: Range[]; current: number }>({ matches: [], current: 0 });

  const search = (next: string) => {
    const found = findText(text.current!, next);
    const first = firstBelow(found);
    setQuery(next);
    setFound({ matches: found, current: first });
    if (found[first]) showMatch(found[first]);
  };

  const go = (step: number) => {
    if (matches.length === 0) return;

    const next = (current + step + matches.length) % matches.length;
    setFound({ matches, current: next });
    showMatch(matches[next]);
  };

  const start = useEffectEvent(() => initial && search(initial));
  useLayoutEffect(() => void start(), []);

  useLayoutEffect(() => {
    markMatches(matches, current);
    return () => markMatches([]);
  }, [matches, current]);

  // The text can change under the bar, by typing or by a sync. The page stays where it is then.
  // The current match keeps its place, not its number.
  const searchAgain = useEffectEvent(() => {
    const found = findText(text.current!, query);
    // The range moves with the text, and collapses if its text is replaced: then only the number is left.
    const old = matches[current];
    const at = old && !old.collapsed ? found.findIndex((match) => match.compareBoundaryPoints(Range.START_TO_START, old) >= 0) : -1;
    setFound({ matches: found, current: at >= 0 ? at : Math.max(0, Math.min(current, found.length - 1)) });
  });
  // A layout effect, so that it stops before the text is gone.
  useLayoutEffect(() => {
    const observer = new MutationObserver(() => searchAgain());
    observer.observe(text.current!, { subtree: true, childList: true, characterData: true });
    return () => observer.disconnect();
  }, [text]);

  const onKeyDown = (event: React.KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;

    if (event.key === "Escape") {
      event.preventDefault();
      onClose(matches[current]);
    } else if (event.key === "Enter" && event.target === input.current) {
      event.preventDefault();
      go(event.shiftKey ? -1 : 1);
    }
  };

  return (
    <div
      role="search"
      aria-label="Find in note"
      onKeyDown={onKeyDown}
      // The input keeps the focus, and a phone its keyboard.
      onMouseDown={(event) => event.target !== input.current && event.preventDefault()}
      className="flex h-full w-full items-center px-2 md:px-6"
    >
      <div className="mx-auto flex w-full max-w-[40rem] items-center gap-0.5">
        <input
          ref={input}
          type="text"
          inputMode="search"
          enterKeyHint="search"
          aria-label="Find in note"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
          placeholder="Find in note"
          value={query}
          onChange={(event) => search(event.target.value)}
          className="h-11 min-w-0 flex-1 rounded-md bg-surface px-3 text-base placeholder:text-faint pointer-fine:h-8 pointer-fine:text-sm"
        />
        <p role="status" className="flex-none px-1 text-xs whitespace-nowrap text-faint tabular-nums">
          {query.trim() && `${matches.length && current + 1} / ${matches.length}`}
        </p>
        <IconButton label="Previous match" disabled={matches.length === 0} onClick={() => go(-1)} className={headerIconClass}>
          <Icon d={chevron} className="size-4 -rotate-90" />
        </IconButton>
        <IconButton label="Next match" disabled={matches.length === 0} onClick={() => go(1)} className={headerIconClass}>
          <Icon d={chevron} className="size-4 rotate-90" />
        </IconButton>
        <IconButton label="Close find" hint="Close" onClick={() => onClose(matches[current])} className={headerIconClass}>
          <Icon d={cross} />
        </IconButton>
      </div>
    </div>
  );
}
