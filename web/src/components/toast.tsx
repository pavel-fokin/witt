import { useEffect, useEffectEvent, useRef, useState } from "react";
import { check, cross, Icon } from "./icon";
import { Button } from "./ui/button";

/** `attempt` tells one notice from the next with the same words. One that failed stays until it is closed. */
export type Notice = { attempt: number; message: string; failed?: boolean; action?: { label: string; run: () => void } };

type Props = {
  notice?: Notice;
  onClose: () => void;
  /** Moves the focus out of the toast before it goes. */
  returnFocus: () => void;
};

type NotificationRegion = HTMLDivElement & { ariaNotify?: (message: string) => void };
const hasAriaNotify = "ariaNotify" in Element.prototype;

export function Toast({ notice, onClose, returnFocus }: Props) {
  const region = useRef<NotificationRegion>(null);

  useEffect(() => {
    if (notice) region.current?.ariaNotify?.(notice.message);
  }, [notice]);

  return (
    // Out of the flow, so that it takes no gap from what it stands beside.
    <div ref={region} role="region" aria-label="Notifications" className="absolute">
      {!hasAriaNotify && (
        <div role="status" className="sr-only">
          {notice && <span key={notice.attempt}>{notice.message}</span>}
        </div>
      )}
      {notice && <Shown key={notice.attempt} notice={notice} onClose={onClose} returnFocus={returnFocus} />}
    </div>
  );
}

function Shown({ notice: { message, failed, action }, onClose, returnFocus }: Props & { notice: Notice }) {
  const popover = useRef<HTMLDivElement>(null);
  const remaining = useRef(6000);
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const paused = hovered || focused;

  const close = () => {
    if (popover.current?.contains(document.activeElement)) returnFocus();
    onClose();
  };
  const expire = useEffectEvent(close);

  useEffect(() => {
    const element = popover.current;
    if (element?.showPopover && !element.matches(":popover-open")) element.showPopover();
  }, []);

  useEffect(() => {
    if (failed || paused) return;

    const started = performance.now();
    const timer = setTimeout(expire, remaining.current);
    return () => {
      clearTimeout(timer);
      remaining.current = Math.max(0, remaining.current - (performance.now() - started));
    };
  }, [failed, paused]);

  return (
    <div
      ref={popover}
      popover="manual"
      className="toast z-20 overflow-visible rounded-md border border-border bg-surface py-1 pr-1 pl-3 text-sm text-text"
      onPointerEnter={(event) => {
        if (event.pointerType === "mouse") setHovered(true);
      }}
      onPointerLeave={() => setHovered(false)}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
    >
      <div className="flex items-center gap-2">
        <Icon d={failed ? cross : check} />
        <p className="min-w-0 wrap-anywhere">{message}</p>
        {action && (
          <Button variant="ghost" onClick={action.run}>
            {action.label}
          </Button>
        )}
        <Button variant="ghost" size="icon" aria-label="Close notification" onClick={close}>
          <Icon d={cross} />
        </Button>
      </div>
    </div>
  );
}
