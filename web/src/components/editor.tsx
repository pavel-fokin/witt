import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import type { Note } from "../api";
import { caretIn, placeCaret, type Caret } from "../caret";
import { useSaving } from "../hooks/use-saving";
import { useShortcut } from "../hooks/use-shortcut";
import { column, PageHeader } from "./page-header";
import { Button, buttonClass } from "./ui/button";

/** Edits a note in the place where it is read, or a new one. `onDone` gets the caret, and the note if it was saved. */
export function Editor({ note, caret, onDone }: { note?: Note; caret?: Caret; onDone: (caret: Caret, saved?: Note) => void }) {
  const { text, id, changed, saved, problem, change, save } = useSaving(note);
  const [finishing, setFinishing] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const area = useRef<HTMLTextAreaElement>(null);

  const finish = async (overwrite = false) => {
    if (finishing) return;

    setFinishing(true);
    const result = await save(overwrite);
    setFinishing(false);
    if (result.ok) onDone(caretIn(area.current!), result.note ?? saved);
  };

  const onOutside = useEffectEvent(() => finish());

  // Before the paint, so the text does not jump.
  const place = useEffectEvent(() => placeCaret(area.current!, caret ?? { offset: text.content.length }));
  useLayoutEffect(() => place(), []);

  // A press outside the text finishes. Both the press and the release count, or selecting past the edge would finish too.
  useEffect(() => {
    let pressed = false;
    const isOutside = (event: Event) => !form.current?.contains(event.target as Node) && !(event.target as Element).closest?.("a, button, dialog, [popover]");
    const onDown = (event: Event) => void (pressed = isOutside(event));
    const onClick = (event: Event) => {
      if (pressed && isOutside(event)) onOutside();
      pressed = false;
    };

    document.addEventListener("pointerdown", onDown);
    document.addEventListener("click", onClick);

    return () => {
      document.removeEventListener("pointerdown", onDown);
      document.removeEventListener("click", onClick);
    };
  }, []);

  useShortcut("s", save);

  return (
    <>
      <PageHeader
        title={note?.title ?? "New note"}
        actions={
          <>
            <span role="status" className="px-2 text-xs text-faint">
              {problem ? "Not saved" : saved && !changed ? "Saved" : "Saved when you finish"}
            </span>
            {!problem?.conflict && (
              <Button type="submit" form="editor" variant="accent" disabled={finishing}>
                Done
              </Button>
            )}
          </>
        }
      />
      <form
        ref={form}
        id="editor"
        className={`${column} flex flex-1 flex-col`}
        onSubmit={(event) => {
          event.preventDefault();
          finish();
        }}
        onKeyDown={(event) => {
          if (event.key === "Escape" && !event.nativeEvent.isComposing) finish();
        }}
      >
        <div className="mb-3 flex flex-wrap gap-2">
          <Field label="Tags, separated by commas" placeholder="Tags" value={text.tags} onChange={(tags) => change({ tags })} />
          <Field label="Why it changed" placeholder="Why it changed (optional)" value={text.reason} onChange={(reason) => change({ reason })} />
        </div>
        {/* Stuck under the header, so the message shows even when the text is long and scrolled. */}
        {problem && (
          <div role="alert" className="sticky top-15 z-10 mb-3 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg bg-surface p-3 pl-4 text-sm">
            {problem.conflict ? (
              <>
                <p className="flex-1 basis-60">
                  <span className="font-medium text-accent">This note was changed while you were editing.</span> Your text is still here.
                </p>
                <div className="flex flex-wrap gap-1">
                  <a href={`/notes/${id}/history`} target="_blank" rel="noreferrer" className={buttonClass("ghost")}>
                    See their version
                  </a>
                  <Button variant="secondary" disabled={finishing} onClick={() => finish(true)}>
                    Save mine over it
                  </Button>
                </div>
              </>
            ) : (
              <p className="font-medium text-accent">{problem.message}</p>
            )}
          </div>
        )}
        <textarea
          ref={area}
          aria-label="Markdown"
          placeholder="Write in markdown. The first line is the title."
          value={text.content}
          // What is typed while the editor closes would be lost.
          readOnly={finishing}
          onChange={(event) => change({ content: event.target.value })}
          spellCheck={false}
          // The caret shows the focus.
          className="min-h-[60dvh] w-full flex-1 resize-none text-base leading-7 outline-none placeholder:text-faint field-sizing-content"
        />
      </form>
    </>
  );
}

/** As tall as the line with the time and tags that it replaces, so the text stays where it was. 16px on touch stops iOS zooming on focus. */
function Field({ label, value, onChange, placeholder }: { label: string; value: string; onChange: (value: string) => void; placeholder: string }) {
  return (
    <input
      aria-label={label}
      placeholder={placeholder}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      className="h-11 min-w-0 flex-1 basis-60 rounded-md bg-surface px-3 text-base placeholder:text-faint pointer-fine:h-7 pointer-fine:px-2 pointer-fine:text-xs"
    />
  );
}
