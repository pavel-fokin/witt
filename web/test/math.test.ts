/** Checks in Chrome that the formulas of a note are drawn, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, create, openPage, page, read, site } from "./helpers.ts";

test("a note shows its formulas drawn", async () => {
  await read(create("Formulas\n\nSpeedup $S(N)$ is bounded:\n\n$$\nS(N)=\\frac{1}{s+(1-s)/N}\n$$"));
  await page.locator("article .katex-display").waitFor();
  assert.equal(await page.locator("article .katex").count(), 2);
  assert.equal(await page.locator("article .katex-error").count(), 0);
});

test("an old version marks the formula that changed", async () => {
  const id = create("Formulas\n\n$$\na+b\n$$");
  cli(["write", id], "Formulas\n\n$$\na-b\n$$");
  await page.goto(`${site}/notes/${id}/revisions/2`);
  await page.locator('article [data-change="added"] .katex-display').waitFor();
  await page.locator('article [data-change="removed"] .katex-display').waitFor();
});

test("a review shows the formula that an agent changed, old and new", async () => {
  const id = create("Formulas\n\n$$\na+b\n$$");
  await read(id);
  cli(["write", id], "Formulas\n\n$$\na-b\n$$");
  await read(id);
  await page.getByRole("button", { name: /^1 change/ }).click();
  await page.locator("article [data-old] .katex-display").waitFor();
  await page.locator("article [data-new][data-box] .katex-display").waitFor();
});

test("a wide formula scrolls in its own box on a phone", async () => {
  await openPage({ viewport: { width: 375, height: 700 } });
  await read(create(`Formulas\n\n$$\n${"a+".repeat(80)}a\n$$`));
  await page.locator("article .katex-display").waitFor();
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
});
