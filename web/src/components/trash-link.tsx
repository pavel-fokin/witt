import { NavLink } from "react-router";
import { useRoot } from "../loaders";
import { Icon, trash } from "./icon";
import { row } from "./user-menu";

/** The way to the trash, above the user menu. Shown only where notes can be deleted. */
export function TrashLink() {
  if (!useRoot().trash) return null;

  return (
    <NavLink
      to="/trash"
      className={`${row} text-muted hover:text-text aria-[current=page]:bg-selected aria-[current=page]:text-text`}
    >
      <Icon d={trash} />
      Trash
    </NavLink>
  );
}
