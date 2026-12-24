import { useLocation, useNavigate, useNavigationType } from "react-router";
import type { Caret } from "../caret";

type Handover = {
  /** Where the person was in the text. */
  place?: Caret;
  fromHistory?: boolean;
  /** The tag chosen on the way to the list, or null for all notes. */
  choose?: string | null;
};

/** What the page before left for this one. After a reload or a step back there is nothing: the browser returns to the place itself. */
export function useArrival(): Handover {
  const { state } = useLocation();

  return useNavigationType() === "POP" ? {} : (state ?? {});
}

/** Goes to a page with the same text, which stays where the person saw it. */
export function useHandOver() {
  const navigate = useNavigate();

  return (to: string, handover: Handover) => navigate(to, { state: handover, preventScrollReset: true });
}
