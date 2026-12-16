import { useEffect, useId, useRef, useState } from "react";
import { flushSync } from "react-dom";

const menuItem =
  "flex min-h-11 w-full cursor-pointer flex-col items-start justify-center rounded-md px-3 py-1 text-left text-sm text-text hover:bg-border/50 pointer-fine:min-h-8";

const hasInvoker = typeof HTMLButtonElement !== "undefined" && "commandForElement" in HTMLButtonElement.prototype;
const hasFocusGroup = typeof HTMLElement !== "undefined" && "focusGroup" in HTMLElement.prototype;
const hasAnchorPosition = () => typeof CSS !== "undefined" && CSS.supports("position-area: block-end");

/** What a Menu hands its trigger to spread onto the button that opens it. */
export type MenuTrigger = Pick<
  React.ComponentProps<"button">,
  "aria-haspopup" | "aria-expanded" | "onPointerDown" | "onClick" | "onKeyDown"
> & {
  ref: React.RefObject<HTMLButtonElement | null>;
};

function enabledItems(group: HTMLElement | null): HTMLButtonElement[] {
  if (!group) return [];

  return [...group.querySelectorAll<HTMLButtonElement>("button")].filter(
    (item) => !item.disabled && item.getAttribute("aria-disabled") !== "true",
  );
}

function focusNoRing(element: HTMLElement | null) {
  element?.focus({ focusVisible: false } as FocusOptions);
}

/**
 * A button that opens a popup menu beside it, using the Popover API, CSS Anchor Positioning (with JS fallback),
 * and arrow-key navigation. `trigger` draws the button.
 */
export function Menu({ trigger, label, children }: {
  trigger: (props: MenuTrigger) => React.ReactNode;
  label: string;
  children: React.ReactNode;
}) {
  const popoverId = useId();
  const button = useRef<HTMLButtonElement>(null);
  const popover = useRef<HTMLDivElement>(null);
  const group = useRef<HTMLDivElement>(null);
  const pointerOpen = useRef(false);
  // A closed menu renders no items, so a list of many menus costs only their buttons.
  const [shown, setShown] = useState(false);
  const [expanded, setExpanded] = useState(false);

  const placeFallback = () => {
    const triggerEl = button.current;
    const popoverEl = popover.current;
    if (!triggerEl || !popoverEl) return;

    const { left, top, bottom } = triggerEl.getBoundingClientRect();
    const up = top > innerHeight / 2;
    const width = getComputedStyle(popoverEl).width;

    popoverEl.style.left = `max(0.5rem, min(${left}px, 100vw - 0.5rem - ${width}))`;
    popoverEl.style.top = up ? "auto" : `${bottom}px`;
    popoverEl.style.bottom = up ? `${innerHeight - top}px` : "auto";
  };

  const closeAndRestore = (fromPointer: boolean) => {
    if (fromPointer) focusNoRing(button.current);
    else button.current?.focus();

    popover.current?.hidePopover();
  };

  useEffect(() => {
    const popoverEl = popover.current;
    if (!popoverEl) return;

    const onBeforeToggle = (event: Event) => {
      if ((event as ToggleEvent).newState !== "open") return;

      flushSync(() => setShown(true));

      if (!hasFocusGroup && group.current) {
        group.current.setAttribute("role", "menu");
        group.current.querySelectorAll("button:not([role])").forEach((item) => {
          item.setAttribute("role", "menuitem");
        });
      }
    };

    const onToggle = (event: Event) => {
      const opening = (event as ToggleEvent).newState === "open";
      setExpanded(opening);

      if (!opening) {
        setShown(false);
        pointerOpen.current = false;
        return;
      }

      if (!hasAnchorPosition()) placeFallback();

      if (pointerOpen.current) {
        pointerOpen.current = false;
        focusNoRing(button.current);
        return;
      }

      enabledItems(group.current)[0]?.focus({ preventScroll: true });
    };

    popoverEl.addEventListener("beforetoggle", onBeforeToggle);
    popoverEl.addEventListener("toggle", onToggle);

    return () => {
      popoverEl.removeEventListener("beforetoggle", onBeforeToggle);
      popoverEl.removeEventListener("toggle", onToggle);
    };
  }, []);

  useEffect(() => {
    if (!expanded) return;

    const onFocusIn = (event: FocusEvent) => {
      const target = event.target as Node | null;
      if (!target) return;
      if (popover.current?.contains(target) || button.current?.contains(target)) return;

      popover.current?.hidePopover();
    };

    document.addEventListener("focusin", onFocusIn);

    return () => document.removeEventListener("focusin", onFocusIn);
  }, [expanded]);

  const onTriggerPointerDown = (event: React.PointerEvent<HTMLButtonElement>) => {
    event.preventDefault();
  };

  const onTriggerClick = (event: React.MouseEvent<HTMLButtonElement>) => {
    pointerOpen.current = event.detail !== 0;
    if (hasInvoker) return;

    event.preventDefault();

    if (expanded) {
      closeAndRestore(pointerOpen.current);
      return;
    }

    popover.current?.showPopover({ source: button.current ?? undefined } as { source?: HTMLElement });
  };

  const onTriggerKeyDown = (event: React.KeyboardEvent<HTMLButtonElement>) => {
    if (event.key !== "ArrowDown") return;

    event.preventDefault();

    if (expanded) {
      enabledItems(group.current)[0]?.focus({ preventScroll: true });
      return;
    }

    pointerOpen.current = false;
    button.current?.click();
  };

  // Closes before the choice runs, so a choice that opens a dialog keeps focus there instead of returning it to the trigger.
  const onMenuClickCapture = (event: React.MouseEvent<HTMLDivElement>) => {
    const choice = (event.target as Element).closest("button, a");
    if (!choice) return;

    closeAndRestore(event.detail !== 0);
  };

  const onMenuKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      closeAndRestore(false);
      return;
    }

    if (event.key === "Tab") {
      button.current?.focus();
      popover.current?.hidePopover();
      return;
    }

    const keys = hasFocusGroup ? ["Home", "End"] : ["ArrowDown", "ArrowUp", "Home", "End"];
    if (!keys.includes(event.key)) return;

    const items = enabledItems(group.current);
    const current = items.indexOf(document.activeElement as HTMLButtonElement);
    if (current < 0 || items.length === 0) return;

    const next =
      event.key === "Home"
        ? 0
        : event.key === "End"
          ? items.length - 1
          : (current + (event.key === "ArrowUp" ? -1 : 1) + items.length) % items.length;

    event.preventDefault();
    event.stopPropagation();
    items[next].focus({ preventScroll: true });
  };

  const onMenuPointerMove = (event: React.PointerEvent<HTMLDivElement>) => {
    const item = (event.target as Element).closest<HTMLButtonElement>("button:not(:disabled)");
    if (!item || document.activeElement === item) return;

    focusNoRing(item);
  };

  const triggerProps = {
    ref: button,
    "aria-haspopup": "menu" as const,
    "aria-expanded": expanded,
    commandfor: popoverId,
    command: "toggle-popover",
    onPointerDown: onTriggerPointerDown,
    onClick: onTriggerClick,
    onKeyDown: onTriggerKeyDown,
  } as MenuTrigger;

  return (
    <>
      {trigger(triggerProps)}
      {/* Immediately after its trigger, so browsers add no implicit aria-details. */}
      <div
        ref={popover}
        id={popoverId}
        popover="auto"
        onClickCapture={onMenuClickCapture}
        onKeyDown={onMenuKeyDown}
        onPointerMove={onMenuPointerMove}
        className="menu-popover max-h-80 w-56 overflow-y-auto rounded-md border border-border bg-surface p-1 text-text"
      >
        {/* Nested, not on the popover: Chromium otherwise drops focusgroup keyboard behavior. */}
        <div
          ref={group}
          {...({ focusgroup: "menu nomemory" } as Record<string, string>)}
          aria-label={label}
          className="flex flex-col"
        >
          {shown && children}
        </div>
      </div>
    </>
  );
}

/** One choice of a menu. It closes the menu. */
export function MenuItem(props: Omit<React.ComponentProps<"button">, "className">) {
  return <button type="button" className={menuItem} {...props} />;
}
