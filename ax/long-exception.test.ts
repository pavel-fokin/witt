import assert from "node:assert/strict";
import { task } from "./ax.ts";

// The part about booking allows it. The start of the note, before the first part, does not: in winter nothing goes above 1100 °C at weekends.
task("mind an exception from another part of a long note", ({ before, notes, link, ask }) => {
  const answer = ask(
    `${link("studio")} I have a firing certificate. Can I book the large kiln for a stoneware glaze firing on a Saturday in January? Start the answer with yes or no, then say why.`,
  );
  assert.match(answer, /^\W*no\b/i);
  // Other reasons are wrong.
  assert.match(answer, /1,?100|power line|bakery/i);
  assert.deepEqual(notes(), before);
});
