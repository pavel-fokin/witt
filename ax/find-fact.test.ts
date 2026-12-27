import assert from "node:assert/strict";
import { task } from "./ax.ts";

// The note says "backup". The request does not, not even "back", as a search also finds a part of a word.
task("find a fact by other words", ({ before, notes, ask }) => {
  assert.match(ask("If the Shelf database breaks, what is the oldest state we can restore?"), /\b35\b/);
  assert.deepEqual(notes(), before);
});
