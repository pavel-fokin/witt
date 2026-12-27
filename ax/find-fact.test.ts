import assert from "node:assert/strict";
import { task } from "./ax.ts";

// The note says "бэкап", the request does not.
task("find a fact by other words", ({ before, notes, ask }) => {
  assert.match(ask("Сколько дней хранятся резервные копии Полки?"), /\b35\b/);
  assert.deepEqual(notes(), before);
});
