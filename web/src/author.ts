import type { Actor } from "./api";

/** Whether it is a person, and not the one whose page this is, who has no id. */
export const isAnotherPerson = ({ type, id }: Actor) => type === "user" && !!id;

/** The person, another person or an agent by its name, or what is known of one that gave none. */
export function nameOf(actor: Actor): string {
  if (actor.id) return actor.id;
  if (actor.type === "user") return "You";

  // Only a program that uses the API is an agent without a name.
  return actor.type === "agent" ? "API" : "Unknown";
}
