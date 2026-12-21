/** Checks in Chrome the column of notes, as a person sees it. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { create, page, read } from "./helpers.ts";

test("a long list of tags scrolls in the column and does not stretch the page", async () => {
  await read(create(`Many tags\n\n${Array.from({ length: 60 }, (_, i) => `#tag${i}`).join(" ")}`));
  await page.getByRole("button", { name: /^Tags/ }).click();
  await page.getByRole("button", { name: "All 60 tags" }).click();

  const { list, column, whole, window } = await page.evaluate(() => {
    const nav = document.querySelector("aside nav")!;
    return { list: nav.scrollHeight, column: nav.clientHeight, whole: document.documentElement.scrollHeight, window: innerHeight };
  });
  assert.ok(list > column, "the tags fit in the column, so this checks nothing");
  assert.equal(whole, window);
});
