import { useEffect, useEffectEvent, useRef, useState } from "react";
import { useLocation, useNavigate, useNavigation } from "react-router";
import { readFilter, useRoot } from "../loaders";
import { Input } from "./ui/input";

/**
 * The filter in the address, and how to change it. A change builds on the address that is still loading, if any:
 * two quick presses both count, and a note that was just clicked still opens.
 */
function useFilter() {
  const navigate = useNavigate();
  const current = useLocation();
  const target = useNavigation().location ?? current;

  const set = (name: string, value: string) => {
    const params = new URLSearchParams(target.search);
    if (value) params.set(name, value);
    else params.delete(name);

    // Replaces the address, so typing leaves no history, unless it takes over a move to another page.
    navigate(
      { pathname: target.pathname, search: params.toString(), hash: target.hash },
      { replace: target.pathname === current.pathname, preventScrollReset: true },
    );
  };

  return { ...readFilter(new URLSearchParams(target.search)), set };
}

/** Filters the list through the server; the answer comes after the typing pauses. */
export function Search() {
  const { q, set } = useFilter();
  const [text, setText] = useState(q);
  const known = useRef(q);

  // The browser's history changed the address: the box follows. What the box itself sent is known already.
  useEffect(() => {
    if (q === known.current) return;
    known.current = q;
    setText(q);
  }, [q]);

  const commit = useEffectEvent(() => {
    known.current = text.trim();
    set("q", known.current);
  });

  useEffect(() => {
    if (text.trim() === known.current) return;

    const timer = setTimeout(commit, 200);
    return () => clearTimeout(timer);
  }, [text]);

  return <Input type="search" aria-label="Search notes" placeholder="Search" value={text} onChange={(event) => setText(event.target.value)} />;
}

/** Toggle chips for the tags of all notes; a note must have every chosen tag. */
export function Tags() {
  const { all } = useRoot();
  const { tags: chosen, set } = useFilter();
  // From the unfiltered list, so the chips stay while the search narrows the notes. A tag from the address stays even if no note has it.
  const tags = [...new Set([...all.flatMap((note) => note.tags), ...chosen])].sort((a, b) => a.localeCompare(b));

  if (tags.length === 0) return null;

  const toggle = (tag: string) => set("tags", (chosen.includes(tag) ? chosen.filter((t) => t !== tag) : [...chosen, tag]).join(","));

  // Many tags scroll in their own box, so they cannot push the list off the screen.
  return (
    <div role="group" aria-label="Tags" className="scroll-list -mx-1 flex max-h-28 flex-none flex-wrap gap-1 overflow-y-auto px-1 py-1">
      {tags.map((tag) => (
        <button
          key={tag}
          type="button"
          aria-pressed={chosen.includes(tag)}
          onClick={() => toggle(tag)}
          className="h-11 max-w-full cursor-pointer truncate rounded-full border border-border px-3 text-sm text-muted hover:border-muted hover:text-text aria-pressed:border-text aria-pressed:bg-text aria-pressed:text-bg pointer-fine:h-7"
        >
          {tag}
        </button>
      ))}
    </div>
  );
}
