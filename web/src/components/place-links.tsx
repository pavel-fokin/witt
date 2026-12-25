import { NavLink } from "react-router";
import { archive, Icon, trash } from "./icon";
import { row } from "./user-menu";

/** The ways to the notes that are not in the lists, above the user menu in the panel. */
export function PlaceLinks() {
  return (
    <>
      <PlaceLink to="/archive" icon={archive}>
        Archive
      </PlaceLink>
      <PlaceLink to="/trash" icon={trash}>
        Recently deleted
      </PlaceLink>
    </>
  );
}

function PlaceLink({ to, icon, children }: { to: string; icon: string; children: React.ReactNode }) {
  return (
    <NavLink to={to} className={`${row} text-muted hover:text-text aria-[current=page]:bg-selected aria-[current=page]:text-text`}>
      <Icon d={icon} />
      {children}
    </NavLink>
  );
}
