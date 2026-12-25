import { NavLink } from "react-router";
import { Icon, trash } from "./icon";
import { row } from "./user-menu";

/** The way to the trash, above the user menu in the panel. */
export function TrashLink() {
  return (
    <NavLink
      to="/trash"
      className={`${row} text-muted hover:text-text aria-[current=page]:bg-selected aria-[current=page]:text-text`}
    >
      <Icon d={trash} />
      Recently deleted
    </NavLink>
  );
}
