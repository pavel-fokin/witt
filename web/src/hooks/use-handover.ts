import { useLocation, useNavigate, useNavigationType } from "react-router";
import type { Caret } from "../caret";
import type { Passage } from "../find";

export type Handover = {
  /** Where the person was in the text. */
  place?: Caret;
  fromHistory?: boolean;
  /** How the tags of the list were chosen: other ones, or by a chip over it. A way back to the list is no choice. */
  choice?: "anew" | "by chip";
  /** What a search has shown of the note. */
  found?: Passage;
  /** Chosen in the panel. */
  fromPanel?: boolean;
};

/** What the page before left for this one. After a reload or a step back there is nothing: the browser returns to the place itself. */
export function useArrival(): Handover {
  const { state } = useLocation();

  return useNavigationType() === "POP" ? {} : (state ?? {});
}

/**
 * The mark of a page opened by a link in a note, the id of that note, or from the search: the key of the page that the search was
 * over, or from the archive. It is no part of a Handover, as it stays with its entry in the history, also over a reload and a step back.
 */
export type LinkState = { from?: string; search?: string; archive?: boolean };

export function useCameFrom(): LinkState {
  const { from, search, archive } = (useLocation().state as LinkState | null) ?? {};

  return { from, search, archive };
}

/** The choice in the list, whose tags a new note opens with. It stays with its entry in the history as well. */
export type NewNoteState = { tags?: string[] };

/** Goes to a page with the same text, which stays where the person saw it. */
export function useHandOver() {
  const navigate = useNavigate();

  return (to: string, handover: Handover) => navigate(to, { state: handover, preventScrollReset: true });
}
