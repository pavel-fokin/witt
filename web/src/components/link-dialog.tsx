import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { useSheetRoom } from "../hooks/use-seen-top";
import { useRoot } from "../loaders";
import { addressIn, addressInLink, addressOf, findNotes, fullAddress, idIn, nameOf, saysAddress, shortAddress } from "../note-links";
import { linkHere, setLink } from "../rich-text";
import { Icon, link as linkIcon } from "./icon";
import { Button } from "./ui/button";
import { searchListClass, searchPanelClass, showSearchPanel } from "./ui/dialog";

type Option = { href: string; label: string; words: string };

/** Asks where the link at the caret or of the selected words leads: to a note, found by its title, or to an address. */
export function LinkDialog({ noteId, onClose }: { noteId?: string; onClose: () => void }) {
  const { all } = useRoot();
  const id = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const [here] = useState(linkHere);
  const target = here && all.find((note) => note.id === idIn(here.href));
  const [text, setText] = useState(target?.title ?? here?.href ?? "");
  const [active, setActive] = useState(0);
  // Then the row chosen is scrolled to.
  const byArrows = useRef(false);
  useSheetRoom();

  useLayoutEffect(() => {
    const field = dialog.current!.querySelector("input")!;
    showSearchPanel(dialog.current!, list.current!, field);
    field.select();
  }, []);

  const options = optionsFor(text);

  function optionsFor(asked: string): Option[] {
    const typed = asked.trim();
    const address = addressIn(typed) ?? addressInLink(typed);
    const toAddress = (href: string) => ({ href, label: `Link to ${shortAddress(href)}`, words: href });
    const noteAt = idIn(address);
    if (address && !noteAt) return [toAddress(address)];

    // An archived note is offered only for its address, or where the link leads to it already.
    const offered = all.filter((note) => note.id !== noteId && (!note.archived || note === target || note.id === noteAt));
    const found = findNotes(noteAt ?? typed, offered);
    // Enter at once changes nothing, also when another note has the same title.
    if (target && asked === target.title) found.sort((a, b) => Number(b === target) - Number(a === target));
    const toNotes = found.map((note) => ({ href: addressOf(note.id), label: note.title || note.id, words: nameOf(note) }));
    const site = fullAddress(typed);
    return site ? [...toNotes, toAddress(site)] : toNotes;
  }

  useEffect(() => {
    if (byArrows.current) list.current!.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" });
  }, [active]);

  const choose = ({ href, words }: Option) => {
    // Words that only name where the link led follow it to the new place.
    const named = !!here && (saysAddress(here.words, here.href) || (!!target && here.words === nameOf(target)));
    dialog.current!.close();
    setLink(href, words, named);
  };

  const onKeyDown = (event: React.KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;

    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      byArrows.current = true;
      setActive(Math.max(0, Math.min(options.length - 1, active + (event.key === "ArrowDown" ? 1 : -1))));
    } else if (event.key === "Enter") {
      event.preventDefault();
      if (options[active]) choose(options[active]);
    }
  };

  return (
    <dialog
      ref={dialog}
      aria-label="Link"
      onClose={onClose}
      // A click on the backdrop lands on the dialog itself.
      onClick={(event) => event.target === event.currentTarget && event.currentTarget.close()}
      className={searchPanelClass}
    >
      <div className="flex flex-none items-center gap-2 border-b border-border py-2 pr-2 pl-4 md:pr-4">
        <span className="text-faint">
          <Icon d={linkIcon} className="size-5 pointer-fine:size-4" />
        </span>
        <input
          type="text"
          enterKeyHint="go"
          role="combobox"
          aria-label="Address or note"
          aria-expanded={options.length > 0}
          aria-controls={id}
          aria-activedescendant={options[active] && `${id}-${active}`}
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          placeholder="Paste an address or find a note"
          value={text}
          onChange={(event) => {
            setText(event.target.value);
            setActive(0);
            byArrows.current = false;
            list.current!.scrollTop = 0;
          }}
          onKeyDown={onKeyDown}
          className="h-11 min-w-32 flex-1 text-base outline-none placeholder:text-faint pointer-fine:h-8 pointer-fine:text-sm"
        />
        <span className="md:hidden">
          <Button variant="ghost" onClick={() => dialog.current!.close()}>
            Cancel
          </Button>
        </span>
      </div>
      <div ref={list} tabIndex={-1} className={searchListClass}>
        <p role="status" className="px-3 text-sm text-faint">
          {options.length === 0 && "No notes found"}
        </p>
        <div role="listbox" id={id} aria-label="Where the link leads">
          {options.map((option, index) => (
            <button
              key={option.href}
              id={`${id}-${index}`}
              type="button"
              role="option"
              aria-selected={index === active}
              tabIndex={-1}
              onClick={() => choose(option)}
              onPointerMove={() => setActive(index)}
              className="flex min-h-12 w-full cursor-pointer items-center rounded-md px-3 py-1.5 text-left text-base aria-selected:bg-selected pointer-fine:min-h-9 pointer-fine:text-sm"
            >
              <span className="line-clamp-2 min-w-0 wrap-anywhere">{option.label}</span>
            </button>
          ))}
        </div>
      </div>
    </dialog>
  );
}
