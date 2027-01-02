import type { NoteSummary } from "./api";

type Shared = Pick<NoteSummary, "sharedBy" | "sharedWith">;

/** Whether anyone else has the note. */
export const isShared = ({ sharedBy, sharedWith }: Shared) => !!sharedBy || !!sharedWith?.length;

const and = new Intl.ListFormat("en");

export const namesOf = (names: string[]) => and.format(names);

/** In a few words who has the note, or nothing for one that nobody else has. */
export function sharingOf({ sharedBy, sharedWith = [] }: Shared): string | undefined {
  if (sharedBy) return sharedWith.length > 0 ? `shared by ${sharedBy}, also with ${namesOf(sharedWith)}` : `shared by ${sharedBy}`;
  if (sharedWith.length > 0) return `shared with ${namesOf(sharedWith)}`;
}
