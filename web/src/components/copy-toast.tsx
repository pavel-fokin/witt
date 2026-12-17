import { useEffect, useEffectEvent, useRef, useState, type RefObject } from "react";
import { check, cross, Icon } from "./icon";
import { Button } from "./ui/button";

export type CopyResult = { attempt: number; what: "Note" | "Note ID"; copied: boolean };

type Props = {
  result?: CopyResult;
  onClose: () => void;
  returnFocus: RefObject<HTMLButtonElement | null>;
};

type NotificationRegion = HTMLDivElement & { ariaNotify?: (message: string) => void };
const hasAriaNotify = "ariaNotify" in Element.prototype;

export function CopyToast({ result, onClose, returnFocus }: Props) {
  const region = useRef<NotificationRegion>(null);
  const message = result ? (result.copied ? `${result.what} copied` : "Copy failed") : "";

  useEffect(() => {
    if (result) region.current?.ariaNotify?.(message);
  }, [result, message]);

  return (
    <div ref={region} role="region" aria-label="Notifications">
      {!hasAriaNotify && (
        <div role="status" className="sr-only">
          {result && <span key={result.attempt}>{message}</span>}
        </div>
      )}
      {result && (
        <Toast key={result.attempt} copied={result.copied} message={message} onClose={onClose} returnFocus={returnFocus} />
      )}
    </div>
  );
}

function Toast({ copied, message, onClose, returnFocus }: Omit<Props, "result"> & { copied: boolean; message: string }) {
  const popover = useRef<HTMLDivElement>(null);
  const remaining = useRef(6000);
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const paused = hovered || focused;

  const close = () => {
    if (popover.current?.contains(document.activeElement)) returnFocus.current?.focus({ preventScroll: true });
    onClose();
  };
  const expire = useEffectEvent(close);

  useEffect(() => {
    const element = popover.current;
    if (element?.showPopover && !element.matches(":popover-open")) element.showPopover();
  }, []);

  useEffect(() => {
    if (!copied || paused) return;

    const started = performance.now();
    const timer = setTimeout(expire, remaining.current);
    return () => {
      clearTimeout(timer);
      remaining.current = Math.max(0, remaining.current - (performance.now() - started));
    };
  }, [copied, paused]);

  return (
    <div
      ref={popover}
      popover="manual"
      className="copy-toast z-20 overflow-visible rounded-md border border-border bg-surface py-1 pr-1 pl-3 text-sm text-text"
      onPointerEnter={(event) => {
        if (event.pointerType === "mouse") setHovered(true);
      }}
      onPointerLeave={() => setHovered(false)}
    >
      <div className="flex items-center gap-2">
        <Icon d={copied ? check : cross} />
        <p className="min-w-0 wrap-anywhere">{message}</p>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Close notification"
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          onClick={close}
        >
          <Icon d={cross} />
        </Button>
      </div>
    </div>
  );
}
