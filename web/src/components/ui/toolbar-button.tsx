import { useEffect, useId, useState } from "react";
import { Button } from "./button";

type Props = Pick<React.ComponentProps<"button">, "children" | "onClick" | "popoverTarget" | "aria-keyshortcuts" | "ref"> & {
  label: string;
  shortcut?: string;
};

/** An icon button with a hint for pointer and keyboard users. */
export function ToolbarButton({ label, shortcut, onClick, ...props }: Props) {
  const labelId = useId();
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const [dismissed, setDismissed] = useState(false);
  const active = !dismissed && (hovered || focused);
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

  return (
    <span
      className="relative inline-flex [&:has(+_:popover-open)>[role=tooltip]]:invisible"
      onPointerEnter={(event) => {
        if (event.pointerType === "touch") return;
        setHovered(true);
        setDismissed(false);
      }}
      onPointerLeave={() => setHovered(false)}
    >
      <Button
        variant="ghost"
        size="icon"
        aria-labelledby={labelId}
        onFocus={(event) => {
          if (!event.currentTarget.matches(":focus-visible")) return;
          setFocused(true);
          setDismissed(false);
        }}
        onBlur={() => setFocused(false)}
        onClick={(event) => {
          setDismissed(true);
          onClick?.(event);
        }}
        {...props}
      />
      <span
        role="tooltip"
        className={`absolute top-full right-0 z-10 pt-1.5 whitespace-nowrap transition-[visibility] duration-0 ${visibility} ${delay}`}
      >
        <span className="flex items-center gap-2 rounded-md border border-border bg-surface px-2 py-1 text-xs text-text">
          <span id={labelId}>{label}</span>
          {shortcut && <kbd className="font-sans text-faint">{shortcut}</kbd>}
        </span>
      </span>
    </span>
  );
}
