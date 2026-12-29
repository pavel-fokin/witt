import { useLayoutEffect, useSyncExternalStore } from "react";
import { useRoot } from "../loaders";
import { idIn, leadsOut, linksItself, nameOf, pageOf, shortAddress } from "../note-links";
import { leaveLink, pressedLink, removeLink, returnToText, takeEscape, watchText, type TextLink } from "../rich-text";
import { BesideText } from "./beside-text";
import { Icon, outside, pencil } from "./icon";
import { Button, buttonClass } from "./ui/button";
import { IconButton } from "./ui/icon-button";

/** At the link that was pressed in the edited text: where it leads, and what can be done to it. */
export function LinkRow({ onChange }: { onChange: () => void }) {
  const link = useSyncExternalStore(watchText, pressedLink);

  return link && <Row key={link.from} link={link} onChange={onChange} />;
}

function Row({ link: { from, to, href, words }, onChange }: { link: TextLink; onChange: () => void }) {
  const { notes } = useRoot();
  const id = idIn(href);
  const note = notes.find((note) => note.id === id);
  const name = note ? nameOf(note) : id ? "Note not found" : shortAddress(href);
  const page = note ? pageOf(href) : leadsOut(href) ? href : undefined;

  useLayoutEffect(() => takeEscape(leaveLink), []);

  /** The same with the focus on what is in the row. */
  const onKeyDown = (event: React.KeyboardEvent) => {
    if (event.key !== "Escape") return;

    event.stopPropagation();
    leaveLink();
    returnToText();
  };

  return (
    <BesideText from={from} to={to} role="group" aria-label="Link" onKeyDown={onKeyDown} className="flex max-w-[min(24rem,calc(100%-3rem))] items-center">
      {page ? (
        // Beside the edit, which goes on.
        <a href={page} target="_blank" rel="noreferrer" aria-label={`Open ${name}`} className={`${buttonClass("ghost")} min-w-0`}>
          <span className="truncate">{name}</span>
          <Icon d={outside} />
        </a>
      ) : (
        <span className="truncate px-3 text-base text-faint pointer-fine:text-sm">{name}</span>
      )}
      <IconButton label="Change link" onClick={onChange}>
        <Icon d={pencil} />
      </IconButton>
      {/* An address in the text is a link by itself. */}
      {!linksItself(words, href) && (
        <Button variant="ghost" onClick={removeLink}>
          Remove
        </Button>
      )}
    </BesideText>
  );
}
