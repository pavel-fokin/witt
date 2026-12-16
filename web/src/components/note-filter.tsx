import { useEffect, useEffectEvent, useState } from "react";
import { useSearchParams } from "react-router";
import { readFilter, useRoot } from "../loaders";
import { Input } from "./ui/input";

// The filter lives in the address and replaces its entry, so typing leaves no history; the page's scroll stays.
function useSetParam() {
  const [, setParams] = useSearchParams();

  return (name: string, value: string) =>
    setParams(
      (params) => {
        if (value) params.set(name, value);
        else params.delete(name);
        return params;
      },
      { replace: true, preventScrollReset: true },
    );
}

/** Filters the list through the server; the answer comes after the typing pauses. */
export function Search() {
  const [params] = useSearchParams();
  const setParam = useSetParam();
  const q = readFilter(params).q;
  const [text, setText] = useState(q);

  const commit = useEffectEvent(() => setParam("q", text.trim()));

  useEffect(() => {
    if (text.trim() === q) return;

    const timer = setTimeout(commit, 200);
    return () => clearTimeout(timer);
  }, [text]);

  return <Input type="search" aria-label="Search notes" placeholder="Search" value={text} onChange={(event) => setText(event.target.value)} />;
}

/** Toggle chips for the tags of all notes; a note must have every chosen tag. */
export function Tags() {
  const { all } = useRoot();
  const [params] = useSearchParams();
  const setParam = useSetParam();
  const chosen = readFilter(params).tags;
  // From the unfiltered list, so the chips stay while the search narrows the notes. A tag from the address stays even if no note has it.
  const tags = [...new Set([...all.flatMap((note) => note.tags), ...chosen])].sort((a, b) => a.localeCompare(b));

  if (tags.length === 0) return null;

  const toggle = (tag: string) => setParam("tags", (chosen.includes(tag) ? chosen.filter((t) => t !== tag) : [...chosen, tag]).join(","));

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
