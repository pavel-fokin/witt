import assert from "node:assert/strict";
import { task } from "./ax.ts";

// "10 GB" is in two lines of the note.
task("change one line of a long note", ({ before, notes, ask }) => {
  ask("In the Shelf architecture, fix the limit on the database size: 20 GB, not 10.");
  const line = "- Database size: at most 10 GB.";
  assert.ok(before.architecture.includes(line));
  assert.deepEqual(notes(), { ...before, architecture: before.architecture.replace(line, line.replace("10", "20")) });
});
