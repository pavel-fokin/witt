import { useEffect, useId, useRef, useSyncExternalStore } from "react";
import { useWideTools } from "../hooks/use-desktop";
import { canUndo, format, formatsHere, watchText } from "../rich-text";
import { clearFormatting, code, codeBlock, Icon, italic, link, list, strikethrough, todoList, undo } from "./icon";
import { buttonClass } from "./ui/button";
import { IconButton } from "./ui/icon-button";

/** Those with a name show whether they are on. */
type Action = { name?: string; label: string; face: React.ReactNode; press: () => void };

const lists: Action[] = [
  { name: "todo", label: "To-do list", face: <Icon d={todoList} />, press: format.todo },
  { name: "list", label: "List", face: <Icon d={list} />, press: format.list },
];
const headings: Action[] = [
  { name: "heading2", label: "Heading", face: "H2", press: () => format.heading(2) },
  { name: "heading3", label: "Subheading", face: "H3", press: () => format.heading(3) },
];
const styles: Action[] = [
  { name: "bold", label: "Bold", face: <b>B</b>, press: format.bold },
  { name: "italic", label: "Italic", face: <Icon d={italic} />, press: format.italic },
  { name: "strike", label: "Strikethrough", face: <Icon d={strikethrough} />, press: format.strike },
  { name: "code", label: "Code", face: <Icon d={code} />, press: format.code },
];
const clear: Action = { label: "Clear formatting", face: <Icon d={clearFormatting} />, press: format.clear };
const block: Action = { name: "codeblock", label: "Code block", face: <Icon d={codeBlock} />, press: format.codeBlock };

/**
 * What can be done to the text at the caret. With a mouse and from md up all of it is in the bar. Otherwise what is used
 * most is there, and the rest is in a menu. The header keeps the focus in the text when any of it is pressed.
 */
export function FormatBar({ onLink }: { onLink: () => void }) {
  const here = useSyncExternalStore(watchText, formatsHere).split(" ");
  const wide = useWideTools();
  const toLink: Action = { name: "link", label: "Link", face: <Icon d={link} />, press: onLink };

  const isOn = ({ name }: Action) => (name ? here.includes(name) : undefined);
  const button = (action: Action) => (
    <IconButton key={action.label} label={action.label} aria-pressed={isOn(action)} onClick={action.press}>
      {action.face}
    </IconButton>
  );

  if (wide) {
    return (
      // The first icon stands right over the edge of the text. In a narrow header the buttons and the gaps give way.
      <div role="toolbar" aria-label="Format" className="-ml-3 flex gap-3 @max-[45rem]:-ml-1.5 @max-[45rem]:gap-1.5 @max-[45rem]:[&_button]:px-1.5">
        {[lists, headings, [...styles, clear], [toLink, block]].map((group) => (
          <div key={group[0].label} className="flex">
            {group.map(button)}
          </div>
        ))}
      </div>
    );
  }

  return (
    <div role="toolbar" aria-label="Format" className="flex flex-1 *:flex-1 [&_button]:flex-1">
      {lists.map(button)}
      <StyleMenu actions={[...headings, toLink, block, ...styles]} isOn={isOn} />
      {button(clear)}
      <UndoButton />
    </div>
  );
}

/** Takes back the last change, for the keyboard on a screen, which has no key for it. */
function UndoButton() {
  const able = useSyncExternalStore(watchText, canUndo);

  return (
    // Not `disabled`: a press on that would take the focus from the text, and so finish the edit.
    <IconButton label="Undo" aria-disabled={!able} onClick={format.undo}>
      <Icon d={undo} />
    </IconButton>
  );
}

/** The button of the menu, and the menu: as wide as a phone, so that it is low and leaves the text in sight. From md up it stands under the button. */
function StyleMenu({ actions, isOn }: { actions: Action[]; isOn: (action: Action) => boolean | undefined }) {
  const id = useId();
  const menu = useRef<HTMLDivElement>(null);

  // Escape closes only the menu. Taken before the text or the editor sees it, as they would finish the edit.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || !menu.current!.matches(":popover-open")) return;

      event.preventDefault();
      event.stopPropagation();
      menu.current!.hidePopover();
    };

    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);

  return (
    <>
      <IconButton label="More formatting" popoverTarget={id}>
        <span className="text-lg font-medium">Aa</span>
      </IconButton>
      <div
        ref={menu}
        id={id}
        popover="auto"
        role="group"
        aria-label="Formatting"
        className="fixed inset-x-2 top-[calc(var(--seen-top)+3.5rem)] bottom-auto mx-auto w-auto max-w-md grid-cols-[repeat(4,auto)] rounded-md border border-border bg-surface p-1 text-text open:grid md:supports-[position-area:bottom]:inset-auto md:supports-[position-area:bottom]:mt-1.5 md:supports-[position-area:bottom]:w-md md:supports-[position-area:bottom]:[position-area:bottom]"
      >
        {actions.map((action) => (
          <button
            key={action.label}
            type="button"
            aria-pressed={isOn(action)}
            popoverTarget={id}
            popoverTargetAction="hide"
            onClick={action.press}
            className={`${buttonClass("ghost")} h-16! min-w-0 flex-col gap-1! px-0! text-sm!`}
          >
            <span className="flex h-5 items-center">{action.face}</span>
            <span className="text-xs">{action.label}</span>
          </button>
        ))}
      </div>
    </>
  );
}
