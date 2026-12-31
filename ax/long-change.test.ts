import assert from "node:assert/strict";
import { task } from "./ax.ts";

// "12 euros" is also the price of a bag of clay.
task("change one of two equal prices in a long note", ({ before, notes, ask }) => {
  ask("In the handbook of the pottery studio, change what a second shelf costs: 15 euros a month, not 12.");
  const price = "A second shelf costs 12 euros a month";
  assert.ok(before.studio.includes(price));
  assert.deepEqual(notes(), { ...before, studio: before.studio.replace(price, price.replace("12", "15")) });
});
