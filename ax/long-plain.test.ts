import assert from "node:assert/strict";
import { task } from "./ax.ts";

// The note has no headings.
task("find a fact in a long note without headings", ({ before, notes, link, ask }) => {
  assert.match(ask(`${link("marta")} How many months of rent does Marta keep in reserve?`), /\b(5|five)\b/i);
  assert.deepEqual(notes(), before);
});
