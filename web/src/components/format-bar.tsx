import { useEffect, useId, useRef, useSyncExternalStore } from "react";
import { format, formatsHere, watchText } from "../rich-text";
import { clearFormatting, code, codeBlock, ellipsis, Icon, italic, link, list, strikethrough, todoList } from "./icon";
import { buttonClass } from "./ui/button";
import { IconButton } from "./ui/icon-button";
import { menuClass } from "./ui/menu";

const buttons = [
  { name: "heading2", label: "Heading", face: "H2", press: () => format.heading(2) },
  { name: "heading3", label: "Subheading", face: "H3", press: () => format.heading(3) },
  { name: "list", label: "List", face: <Icon d={list} />, press: format.list },
  { name: "bold", label: "Bold", face: <b>B</b>, press: format.bold },
  { name: "code", label: "Code", face: <Icon d={code} />, press: format.code },
];

// What there is no room for in the bar, after the link. Those with a name show whether they are on.
const more = [
  { name: "todo", label: "To-do list", icon: todoList, press: format.todo },
  { name: "codeblock", label: "Code block", icon: codeBlock, press: format.codeBlock },
  { name: "italic", label: "Italic", icon: italic, press: format.italic },
  { name: "strike", label: "Strikethrough", icon: strikethrough, press: format.strike },
  { label: "Clear formatting", icon: clearFormatting, press: format.clear },
];

// The text keeps the focus and the selection, and a phone its keyboard.
const keepFocus = (event: React.MouseEvent) => event.preventDefault();

/** What can be done to the text at the caret. */
export function FormatBar({ onLink }: { onLink: () => void }) {
  const here = useSyncExternalStore(watchText, formatsHere).split(" ");

  const menuId = useId();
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
      {/* From md up the first name stands right over the edge of the text. Below it the buttons get narrower than 44px where there is no room. */}
      <div role="toolbar" aria-label="Format" onMouseDown={keepFocus} className="flex max-md:min-w-0 max-md:flex-1 max-md:*:min-w-0! max-md:*:flex-1 max-md:[&_button]:min-w-0! max-md:[&_button]:flex-1 max-md:[&_button]:px-0! md:-ml-3">
        {buttons.map(({ name, label, face, press }) => (
          <IconButton key={name} label={label} aria-pressed={here.includes(name)} onClick={press}>
            {face}
          </IconButton>
        ))}
        <IconButton label="More formatting" popoverTarget={menuId}>
          <Icon d={ellipsis} className="size-4 stroke-[2.5]" />
        </IconButton>
      </div>
      <div
        ref={menu}
        id={menuId}
        popover="auto"
        role="group"
        aria-label="Formatting"
        onMouseDown={keepFocus}
        className={menuClass}
      >
        {[{ name: "link", label: "Link", icon: link, press: onLink }, ...more].map(({ name, label, icon, press }) => (
          <button
            key={label}
            type="button"
            aria-pressed={name ? here.includes(name) : undefined}
            popoverTarget={menuId}
            popoverTargetAction="hide"
            onClick={press}
            className={`${buttonClass("ghost")} w-full justify-start`}
          >
            <Icon d={icon} />
            {label}
          </button>
        ))}
      </div>
    </>
  );
}
