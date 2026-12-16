import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import type { Note } from "../api";
import type { Caret } from "../caret";
import { useSaving } from "../hooks/use-saving";
import { useShortcut } from "../hooks/use-shortcut";
import { caretInText, lockText, openText, placeCaret } from "../rich-text";
import { FormatBar } from "./format-bar";
import { check, Icon } from "./icon";
import { Back, column, PageHeader } from "./page-header";
import { Button, buttonClass } from "./ui/button";

/** Edits a note in the place where it is read, or a new one. `onDone` gets the caret, and the note if it was saved. */
export function Editor({ note, caret, onDone }: { note?: Note; caret?: Caret; onDone: (caret: Caret, saved?: Note) => void }) {
  const { text, id, saved, problem, change, save } = useSaving(note);
  const [finishing, setFinishing] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const area = useRef<HTMLDivElement>(null);

  const finish = async (overwrite = false) => {
    if (finishing) return;

    setFinishing(true);
    lockText(true);
    const result = await save(overwrite);
    lockText(false);
    setFinishing(false);
    if (result.ok) onDone(caretInText(), result.note ?? saved);
  };

  const onFinish = useEffectEvent(() => finish());

  // Before the paint, so the text does not jump.
  const open = useEffectEvent(() => {
    const close = openText(area.current!, text.content, (content) => change({ content }));
    placeCaret(caret);
    return close;
  });
  useLayoutEffect(() => open(), []);

  // A press outside the text finishes. Both the press and the release count, or selecting past the edge would finish too.
  useEffect(() => {
    let pressed = false;
    const isOutside = (event: Event) => !root.current?.contains(event.target as Node) && !(event.target as Element).closest?.("a, button, dialog, [popover], [role=toolbar]");
    const onDown = (event: Event) => void (pressed = isOutside(event));
    const onClick = (event: Event) => {
      if (pressed && isOutside(event)) onFinish();
      pressed = false;
    };

    document.addEventListener("pointerdown", onDown);
    document.addEventListener("click", onClick);

    return () => {
      document.removeEventListener("pointerdown", onDown);
      document.removeEventListener("click", onClick);
    };
  }, []);

  // The ✓ over the keyboard of a phone takes the focus from the text, and that finishes too.
  useEffect(() => {
    if (!matchMedia("(pointer: coarse)").matches) return;

    let timer: number | undefined;
    const onFocusOut = () => {
      clearTimeout(timer);
      // The focus may be on its way to a field here, or leave with the whole page.
      timer = window.setTimeout(() => {
        if (document.hasFocus() && document.activeElement === document.body) onFinish();
      }, 100);
    };
    // A button and a link do their own work, and the keyboard stays.
    const keepFocus = (event: Event) => {
      const target = event.target as Element;
      if (target.closest("a, button") && !area.current?.contains(target)) event.preventDefault();
    };

    const edited = root.current!;
    edited.addEventListener("focusout", onFocusOut);
    document.addEventListener("mousedown", keepFocus);

    return () => {
      clearTimeout(timer);
      edited.removeEventListener("focusout", onFocusOut);
      document.removeEventListener("mousedown", keepFocus);
    };
  }, []);

  // With the keyboard open, iOS moves the page up under the edge of the screen, and the header with it.
  useEffect(() => {
    const seen = window.visualViewport!;
    const { style } = document.documentElement;
    const follow = () => style.setProperty("--seen-top", `${Math.max(0, seen.offsetTop)}px`);
    follow();
    seen.addEventListener("resize", follow);
    seen.addEventListener("scroll", follow);

    return () => {
      style.removeProperty("--seen-top");
      seen.removeEventListener("resize", follow);
      seen.removeEventListener("scroll", follow);
    };
  }, []);

  useShortcut("s", save);

  return (
    <>
      <PageHeader
        title={note?.title ?? "New note"}
        back={<Back to="/" label="Notes" short />}
        tools={
          <>
            <FormatBar />
            <button
              type="button"
              aria-label="Done"
              title="Done"
              disabled={finishing}
              onClick={() => finish()}
              className="ml-auto flex size-11 flex-none cursor-pointer items-center justify-center rounded-full bg-accent text-bg transition-colors hover:bg-accent/85 disabled:opacity-50 pointer-fine:size-8"
            >
              <Icon d={check} className="size-5 pointer-fine:size-4" />
            </button>
          </>
        }
      />
      <div
        ref={root}
        className={`${column} flex flex-1 flex-col`}
        onKeyDown={(event) => {
          const done = event.key === "Escape" || (event.key === "Enter" && event.target instanceof HTMLInputElement);
          if (done && !event.nativeEvent.isComposing) finish();
        }}
      >
        <div className="mb-3 flex flex-wrap gap-2">
          <Field label="Tags, separated by commas" placeholder="Tags" value={text.tags} onChange={(tags) => change({ tags })} />
          <Field label="Why it changed" placeholder="Why it changed (optional)" value={text.reason} onChange={(reason) => change({ reason })} />
        </div>
        {/* Stuck under the header, so the message shows even when the text is long and scrolled. */}
        {problem && (
          <div role="alert" className="sticky top-[calc(var(--seen-top)+3.75rem)] z-10 mb-3 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg bg-surface p-3 pl-4 text-sm">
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
        <div ref={area} className="flex flex-1 flex-col" data-placeholder={text.content.trim() ? undefined : "Write here. The first line is the title."} />
      </div>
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
