type Props = Pick<React.ComponentProps<"div">, "children" | "ref"> & {
  /** What the button that opens it names in its `popoverTarget`. */
  id: string;
  label: string;
};

/**
 * The menu of a page: a sheet from the bottom of a phone, and from md up a card under the button that opens it. Without anchor
 * positioning the card stands in the corner under the header.
 */
export function Menu({ label, children, ...props }: Props) {
  return (
    <div
      {...props}
      popover="auto"
      role="group"
      aria-label={label}
      // Below md it covers the page, so that a tap beside the sheet only closes it, and does not press what is under it.
      onClick={(event) => event.target === event.currentTarget && event.currentTarget.hidePopover()}
      className="menu fixed text-text max-md:inset-0 max-md:size-full max-md:touch-none max-md:flex-col max-md:justify-end max-md:open:flex md:inset-auto md:w-52 md:rounded-md md:border md:border-border md:bg-surface md:pointer-fine:w-44 md:supports-[position-area:bottom]:mt-1.5 md:supports-[position-area:bottom]:[position-area:bottom_span-left] md:not-supports-[position-area:bottom]:top-[calc(var(--seen-top)+3.5rem)] md:not-supports-[position-area:bottom]:right-6"
    >
      <div className="p-1 max-md:max-h-[calc(100%-3.5rem)] max-md:overflow-y-auto max-md:overscroll-contain max-md:rounded-t-2xl max-md:bg-panel max-md:p-2 max-md:pb-[max(0.5rem,env(safe-area-inset-bottom,0px))]">{children}</div>
    </div>
  );
}

/** A line between the groups of a menu. */
export const MenuLine = () => <hr className="my-1 border-border" />;
