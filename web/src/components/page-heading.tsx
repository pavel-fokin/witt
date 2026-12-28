import { useLayoutEffect } from "react";
import { useLocation } from "react-router";
import { moveFocus } from "../focus";
import { useDesktop } from "../hooks/use-desktop";
import { useArrival } from "../hooks/use-handover";

const headingId = "page-heading";

export const focusHeading = () => moveFocus(document.getElementById(headingId));

/** The heading in the header of a page that the panel leads to. */
export const Heading = ({ children }: { children: React.ReactNode }) => (
  <h1 id={headingId} tabIndex={-1} className="min-w-0 truncate rounded-md px-1 text-xl font-semibold tracking-tight">
    {children}
  </h1>
);

/** The heading of the archive, the trash or the settings. Below md the panel is a dialog, and after a choice there the focus goes to the heading. */
export function PlaceHeading({ children }: { children: React.ReactNode }) {
  const desktop = useDesktop();
  const { fromPanel } = useArrival();
  const { key } = useLocation();

  useLayoutEffect(() => {
    if (!desktop && fromPanel) focusHeading();
  }, [key]);

  return <Heading>{children}</Heading>;
}
