import type { Actor } from "./api";

/** The person, an agent by its name, or what is known of one that gave none. */
export function nameOf(actor: Actor): string {
  if (actor.type === "user") return "You";
  if (actor.id) return actor.id;

  // Only a program that uses the API is an agent without a name.
  return actor.type === "agent" ? "API" : "Unknown";
}
