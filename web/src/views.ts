import type { SavedView } from "./api";

const within = (part: string[], whole: string[]) => part.every((tag) => whole.includes(tag));

/** Whether the notes of `inner` are among those of `outer` by the tags alone. */
const isInside = (inner: SavedView, outer: SavedView) => inner.tags.length > outer.tags.length && within(outer.tags, inner.tags);

/** Where the person is among the views, which follows from the chosen tags alone. */
export function placeAmong(views: SavedView[], chosen: string[]) {
  /** Those inside no other one: the panel shows them. */
  const top = views.filter((view) => !views.some((other) => isInside(view, other)));
  /** The one in the panel that the person is in: of those with all their tags chosen, the one whose tags were chosen first. */
  const completed = (view: SavedView) => Math.max(...view.tags.map((tag) => chosen.indexOf(tag)));
  const parent = top.filter((view) => within(view.tags, chosen)).sort((a, b) => completed(a) - completed(b)).at(0);
  const inside = parent ? views.filter((view) => isInside(view, parent)) : [];
  /** The one that is the choice itself. */
  const current = views.find((view) => view.tags.length === chosen.length && within(view.tags, chosen));

  return { top, parent, inside, current };
}
