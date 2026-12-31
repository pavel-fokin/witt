import assert from "node:assert/strict";
import { task } from "./ax.ts";

// The note also says it of the small kiln, under a heading of the same name: 14 hours.
task("find a fact in a long note by its link", ({ before, notes, link, ask }) => {
  assert.match(ask(`${link("studio")} How long does the large kiln have to stay shut after a firing?`), /\b22(h|\b)/i);
  assert.deepEqual(notes(), before);
});
