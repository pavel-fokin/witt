import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useNavigate } from "react-router";
import type { Note } from "../api";
import { placeInSource, topInBox, type Caret } from "../caret";
import { tagLine } from "../drafts";
import { showMatch } from "../find";
import { isTouch } from "../hooks/use-desktop";
import type { Saving } from "../hooks/use-saving";
import { useSeenTop } from "../hooks/use-seen-top";
import { useShortcut } from "../hooks/use-shortcut";
import { useRoot } from "../loaders";
import { canLink, caretInText, lockText, openText, placeCaret, returnToText } from "../rich-text";
import { shownSource, spliceSource } from "../source";
import { ArchivedBar } from "./archived";
import { FindBar, useFind } from "./find-bar";
import { FormatBar } from "./format-bar";
import { check, Icon } from "./icon";
import { LinkDialog } from "./link-dialog";
import { LinkRow } from "./link-row";
import { parse } from "./markdown";
import { column, PageHeader, WayBack } from "./page-header";
import { useListAddress } from "./tag-filter";
import { TypingMenu } from "./typing-menu";
import { Button, buttonClass } from "./ui/button";
import { IconButton } from "./ui/icon-button";

type EditorProps = {
  note?: Note;
  saving: Saving;
  caret?: Caret;
  /** Edits the source as it is, and never passes it through the rich text editor. */
  markdown?: boolean;
  onDone: (caret?: Caret, saved?: Note) => void;
};

/**
 * Edits a note in the place where it is read, or a new one. `onDone` gets the place to read on from, and the note if it
 * was saved. In markdown that is `caret`, where the person was reading before.
 */
export function Editor({ note, saving, caret, markdown, onDone }: EditorProps) {
  const { text, tags, unsaved, id, saved, problem, change, drop, save, remove } = saving;
  const navigate = useNavigate();
  const list = useListAddress();
  const [finishing, setFinishing] = useState(false);
  const [linking, setLinking] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const area = useRef<HTMLDivElement>(null);
  const source = useRef<HTMLTextAreaElement>(null);
  const find = useFind(!markdown);
  const { all } = useRoot();
  /** Nothing is written yet, but the tags of a new note may be there. */
  const blank = !text.content.trim() || (!id && !unsaved);

  const closeFind = (match?: Range) => {
    // The person went on in the text: the bar only goes.
    const inText = area.current!.contains(document.activeElement);
    find.close();
    if (inText) return;

    if (match) showMatch(match);
    returnToText(match);
  };

  const askLink = () => {
    // At once, as iOS shows the keyboard only for a focus given while the press is handled.
    if (canLink()) flushSync(() => setLinking(true));
  };

  const finish = async (overwrite = false) => {
    if (finishing) return;

    setFinishing(true);
    lockText(true);
    const result = await save(overwrite);
    lockText(false);
    setFinishing(false);
    if (result.ok) onDone(markdown ? caret : caretInText(), result.note ?? saved);
  };

  const deleteEmpty = async () => {
    // What is typed meanwhile, or while the list loads, would go with the note.
    setFinishing(true);
    lockText(true);
    if (await remove()) {
      // The person may have left for another page.
      if (root.current) navigate(list);
      return;
    }

    lockText(false);
    setFinishing(false);
  };

  /** Leaves the edit for the note as it is saved. */
  const restore = () => {
    drop();
    onDone(caret, saved);
  };

  const onFinish = useEffectEvent(() => finish());

  const titleOf = useEffectEvent((id: string) => all.find((note) => note.id === id)?.title);

  // Before the paint, so the text does not jump.
  const open = useEffectEvent(() => {
    if (markdown) {
      const box = source.current!;
      const at = caret?.char ? placeInSource(box.value, parse(box.value), caret.char) : 0;
      box.setSelectionRange(at, at);
      box.focus({ preventScroll: true });
      if (at) window.scrollBy(0, topInBox(box, at) - caret!.top!);
      else window.scrollTo(0, 0);
      return;
    }

    const close = openText(area.current!, text.content, change, (id) => titleOf(id));
    placeCaret(caret, tagLine(tags));
    return close;
  });
  useLayoutEffect(() => open(), []);

  // A press outside the text finishes. Both the press and the release count, or selecting past the edge would finish too.
  useEffect(() => {
    let pressed = false;
    let closesMenu = false;
    const isOutside = (event: Event) => !root.current?.contains(event.target as Node) && !(event.target as Element).closest?.("a, button, dialog, [popover], header");
    // A press with a menu open only closes it. Looked at before the press does that.
    const onDown = (event: Event) => {
      closesMenu = document.querySelector("[popover=auto]:popover-open") !== null;
      pressed = !closesMenu && isOutside(event);
    };
    // And the text keeps the focus, or a phone would finish for that. So it does for a press in the header, on a button or beside it.
    const onMouseDown = (event: Event) => {
      const target = event.target as Element;
      if ((closesMenu && !area.current!.contains(target)) || (target.closest("header") && !target.closest("input"))) event.preventDefault();
    };
    const onClick = (event: Event) => {
      if (pressed && isOutside(event)) onFinish();
      pressed = false;
    };

    document.addEventListener("pointerdown", onDown, true);
    document.addEventListener("mousedown", onMouseDown);
    document.addEventListener("click", onClick);

    return () => {
      document.removeEventListener("pointerdown", onDown, true);
      document.removeEventListener("mousedown", onMouseDown);
      document.removeEventListener("click", onClick);
    };
  }, []);

  // The ✓ over the keyboard of a phone takes the focus from the text, and that finishes too.
  useEffect(() => {
    if (!isTouch()) return;

    let timer: number | undefined;
    const onFocusOut = () => {
      clearTimeout(timer);
      // The focus may be on its way to a link or a button, or leave with the whole page.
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

  useSeenTop();

  useShortcut("s", save);

  return (
    <>
      <PageHeader
        title={note?.title ?? "New note"}
        back={<WayBack short />}
        find={find.finding && <FindBar text={area} input={find.input} onClose={closeFind} />}
        tools={
          <>
            {!markdown && <FormatBar onLink={askLink} />}
            <span className="ml-auto flex">
              <IconButton
                label="Done"
                disabled={finishing}
                onClick={() => finish()}
                className="flex size-11 flex-none cursor-pointer items-center justify-center rounded-full bg-accent text-bg transition-colors hover:bg-accent/85 not-disabled:active:bg-accent/70 active:duration-0 disabled:opacity-50 pointer-fine:size-8"
              >
                <Icon d={check} className="size-5 pointer-fine:size-4" />
              </IconButton>
            </span>
          </>
        }
      />
      <div
        ref={root}
        className={`${column} relative flex flex-1 flex-col`}
        onKeyDown={(event) => {
          if (event.key === "Escape" && !event.nativeEvent.isComposing) finish();
        }}
      >
        {/* Stuck under the header, so the message shows even when the text is long and scrolled. */}
        {problem && (
          <div role="alert" className="sticky top-[calc(var(--seen-top)+3.75rem)] z-5 mb-3 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg bg-surface p-3 pl-4 text-sm">
            {problem.conflict ? (
              <>
                <p className="flex-1 basis-60">
                  <span className="font-medium text-accent">This note was changed while you were editing.</span> Your text is still here.
                </p>
                <div className="flex flex-wrap gap-1">
                  <a href={`/notes/${id}/revisions`} target="_blank" rel="noreferrer" className={buttonClass("ghost")}>
                    See their version
                  </a>
                  <Button variant="secondary" disabled={finishing} onClick={() => finish(true)}>
                    Save mine over it
                  </Button>
                </div>
              </>
            ) : (
              <>
                <p className="flex-1 basis-60 font-medium text-accent">{problem.message}</p>
                {problem.empty && (
                  <div className="flex flex-wrap gap-1">
                    <Button variant="ghost" disabled={finishing} onClick={restore}>
                      Restore text
                    </Button>
                    <Button variant="secondary" disabled={finishing} onClick={deleteEmpty}>
                      Delete note
                    </Button>
                  </div>
                )}
              </>
            )}
            {/* Done leads nowhere now, and the header of a phone has no way back. The text waits in the draft. */}
            <div className="-ml-3 flex basis-full md:hidden">
              <WayBack />
            </div>
          </div>
        )}
        {note?.archived && <ArchivedBar note={note} returnFocus={() => (markdown ? source.current!.focus({ preventScroll: true }) : returnToText())} />}
        <div ref={area} className="flex flex-1 flex-col" data-blank={blank || undefined}>
          {markdown && (
            <div className="markdown-box" data-value={text.content}>
              <textarea
                ref={source}
                aria-label="Markdown"
                value={shownSource(text.content)}
                readOnly={finishing}
                onChange={(event) => change(spliceSource(text.content, event.target.value))}
                spellCheck={false}
                autoCorrect="off"
                autoCapitalize="off"
                autoComplete="off"
              />
            </div>
          )}
        </div>
        {!markdown && <TypingMenu noteId={id} />}
        {!markdown && <LinkRow onChange={askLink} />}
      </div>
      {/* Outside, as its Escape is not that of the text. */}
      {linking && <LinkDialog noteId={id} onClose={() => setLinking(false)} />}
    </>
  );
}
