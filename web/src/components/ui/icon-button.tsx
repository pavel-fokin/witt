import { useEffect, useState } from "react";
import { Link } from "react-router";
import { buttonClass } from "./button";

/** The look of an icon button. */
const iconClass = buttonClass("ghost", "icon");
/** One that keeps its width, and on touch is as wide as it is high. */
export const wideIconClass = `${iconClass} flex-none pointer-coarse:min-w-11`;
/** One in the page header. On touch its icon is larger, and has the room of the padding. */
export const headerIconClass = `${wideIconClass} pointer-coarse:px-0 pointer-coarse:[&>svg]:size-6!`;

// Whether Tab was the last thing pressed. `:focus-visible` does not tell: it is also there when a script moves the focus
// from a field, as when the search closes on a phone.
let tabbed = false;
window.addEventListener("keydown", (event) => (tabbed = event.key === "Tab"), true);
window.addEventListener("pointerdown", () => (tabbed = false), true);

type Props = Pick<
  React.ComponentProps<"button">,
  "children" | "id" | "ref" | "disabled" | "popoverTarget" | "onClick" | "onMouseDown" | "aria-disabled" | "aria-expanded" | "aria-keyshortcuts" | "aria-pressed"
> & {
  /** The name of the button, and what its hint says. */
  label: string;
  /** What the hint says instead, where the name has to say more. */
  hint?: string;
  shortcut?: string;
  /** Makes it a link. */
  to?: string;
  /** What the link gives the page it leads to. */
  state?: unknown;
  /** The hint opens down and to the left: these turn it round where that would cut it. */
  up?: boolean;
  toRight?: boolean;
  className?: string;
};

/** A button or a link with only an icon to see, and a hint for pointer and keyboard users. */
export function IconButton({ label, hint = label, shortcut, to, state, up, toRight, className = iconClass, children, onClick, ...props }: Props) {
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const [dismissed, setDismissed] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const active = !dismissed && !menuOpen && (hovered || focused);
  const visibility = active ? "visible" : "invisible";
  const delay = active && !focused ? "delay-[250ms]" : "";

  useEffect(() => {
    if (!active) return;

    const dismiss = (event: KeyboardEvent) => {
      if (event.key === "Escape") setDismissed(true);
    };
    window.addEventListener("keydown", dismiss);
    return () => window.removeEventListener("keydown", dismiss);
  }, [active]);

  // The hint would lie over the button's own menu.
  useEffect(() => {
    const menu = props.popoverTarget && document.getElementById(props.popoverTarget);
    if (!menu) return;

    const onToggle = (event: Event) => setMenuOpen((event as ToggleEvent).newState === "open");
    menu.addEventListener("toggle", onToggle);
    return () => menu.removeEventListener("toggle", onToggle);
  }, [props.popoverTarget]);

  const control = {
    "aria-label": label,
    className,
    children,
    onFocus: () => {
      if (!tabbed) return;
      setFocused(true);
      setDismissed(false);
    },
    onBlur: () => setFocused(false),
    onClick: (event: React.MouseEvent<HTMLElement>) => {
      setDismissed(true);
      onClick?.(event as React.MouseEvent<HTMLButtonElement>);
    },
  };

  return (
    <span
      className="relative flex"
      onPointerEnter={(event) => {
        if (event.pointerType === "touch") return;
        setHovered(true);
        setDismissed(false);
      }}
      onPointerLeave={() => setHovered(false)}
    >
      {to ? <Link to={to} state={state} {...control} /> : <button type="button" {...props} {...control} />}
      {/* It takes no press from what it lies over. */}
      <span
        role="tooltip"
        className={`pointer-events-none absolute z-10 whitespace-nowrap transition-[visibility] duration-0 ${up ? "bottom-full pb-1.5" : "top-full pt-1.5"} ${toRight ? "left-0" : "right-0"} ${visibility} ${delay}`}
      >
        <span className="flex items-center gap-2 rounded-md border border-border bg-surface px-2 py-1 text-xs text-text">
          {hint}
          {shortcut && <kbd className="font-sans text-faint">{shortcut}</kbd>}
        </span>
      </span>
    </span>
  );
}
