import { useEffectEvent, useLayoutEffect, useRef } from "react";
import { whereIs } from "../rich-text";

type Props = Omit<React.ComponentProps<"div">, "ref"> & {
  /** The places in the document where what it is for starts and ends. */
  from: number;
  to?: number;
};

/**
 * A box for a part of the edited text: under it, or over it when the window, or the keyboard of a phone, leaves no room
 * below. Stands in the positioned box that the text is in. The text keeps the focus, and a phone its keyboard.
 */
export function BesideText({ from, to = from, className, ...props }: Props) {
  const box = useRef<HTMLDivElement>(null);

  const place = useEffectEvent(() => {
    const { style, offsetParent, offsetWidth, offsetHeight } = box.current!;
    const around = offsetParent!.getBoundingClientRect();
    const start = whereIs(from);
    const seen = window.visualViewport!;
    const under = whereIs(to).bottom + 4;
    const over = start.top - 4 - offsetHeight;
    const header = seen.offsetTop + 60;
    const fits = under + offsetHeight <= seen.offsetTop + seen.height || over < header;

    style.top = `${(fits ? under : over) - around.top}px`;
    style.left = `${Math.max(0, Math.min(start.left - around.left, around.width - offsetWidth - 24))}px`;
  });
  useLayoutEffect(() => place(), [from, to]);

  return <div ref={box} onMouseDown={(event) => event.preventDefault()} className={`absolute z-10 rounded-md border border-border bg-surface p-1 ${className}`} {...props} />;
}
