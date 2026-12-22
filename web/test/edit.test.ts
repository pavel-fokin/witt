/** Checks in Chrome how a note enters editing from reading, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, openPage, page, read, text, type } from "./helpers.ts";

/** Where a character inside `word` lies in the article. */
const pointIn = (word: string, offset = 2) =>
  page.locator("article").evaluate(
    (article, [target, at]) => {
      const walker = document.createTreeWalker(article, NodeFilter.SHOW_TEXT);
      while (walker.nextNode()) {
        const node = walker.currentNode as Text;
        const start = node.data.indexOf(target);
        if (start < 0) continue;

        const range = document.createRange();
        range.setStart(node, start + at);
        range.setEnd(node, start + at + 1);
        const box = range.getBoundingClientRect();
        return { x: box.left + 1, y: box.top + box.height / 2 };
      }
      throw new Error(`not found: ${target}`);
    },
    [word, offset] as const,
  );

test("a single click and selecting text stay in reading; a double click edits at that place", async () => {
  const id = create("Read\n\nthe second line of words");
  await read(id);

  const start = await pointIn("second", 0);
  const inside = await pointIn("second", 2);
  const end = await pointIn("line", 3);

  await page.mouse.click(inside.x, inside.y);
  assert.equal(await text().count(), 0);

  await page.mouse.move(start.x, start.y);
  await page.mouse.down();
  await page.mouse.move(end.x, end.y);
  await page.mouse.up();
  assert.equal(await text().count(), 0);
  assert.match(await page.evaluate(() => String(getSelection())), /second/);

  // Double-click and drag selects word by word without opening the editor.
  await page.mouse.click(start.x, start.y);
  await page.mouse.down({ clickCount: 2 });
  await page.mouse.move(end.x, end.y);
  await page.mouse.up({ clickCount: 2 });
  assert.equal(await text().count(), 0);
  assert.match(await page.evaluate(() => String(getSelection())), /second line/);

  await page.mouse.dblclick(inside.x, inside.y);
  await text().waitFor();
  assert.equal(await page.evaluate(() => getSelection()?.isCollapsed), true);
  await type("X");
  await done();
  assert.equal(contentOf(id), "Read\n\nthe seXcond line of words");
});

test("closing the actions menu on the text does not start editing", async () => {
  const id = create("Menu\n\nthe second line");
  await read(id);
  const { x, y } = await pointIn("second");
  const menu = page.getByRole("group", { name: "Note actions" });

  await page.getByRole("button", { name: "More actions" }).click();
  assert.equal(await menu.isVisible(), true);
  await page.mouse.dblclick(x, y);
  assert.equal(await menu.isVisible(), false);
  assert.equal(await text().count(), 0);

  await page.mouse.dblclick(x, y);
  await text().waitFor();
});

test("Edit in the actions menu opens the editor", async () => {
  const id = create("Action\n\nsome text");
  await read(id);

  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await text().waitFor();
});

test("on a phone only two quick close taps start editing at that place", async () => {
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const id = create("Phone\n\nfirst paragraph here\n\nthe second line of words");
  await read(id);

  assert.equal(await page.locator("article").evaluate((article) => getComputedStyle(article).touchAction), "manipulation");

  const first = await pointIn("first");
  const second = await pointIn("second");

  // One tap does not edit, nor do two slow taps.
  await page.touchscreen.tap(second.x, second.y);
  assert.equal(await text().count(), 0);
  await page.waitForTimeout(450);
  await page.touchscreen.tap(second.x, second.y);
  assert.equal(await text().count(), 0);

  // Two quick taps far apart do not edit either.
  await page.waitForTimeout(450);
  await page.touchscreen.tap(first.x, first.y);
  await page.touchscreen.tap(second.x, second.y);
  assert.equal(await text().count(), 0);

  // Closing an open actions menu on a phone never counts as the first tap.
  const menu = page.getByRole("group", { name: "Note actions" });
  await page.getByRole("button", { name: "More actions" }).tap();
  assert.equal(await menu.isVisible(), true);
  await page.touchscreen.tap(second.x, second.y);
  await page.touchscreen.tap(second.x, second.y);
  assert.equal(await menu.isVisible(), false);
  assert.equal(await text().count(), 0);

  // Two quick close taps edit at that point.
  await page.waitForTimeout(450);
  await page.touchscreen.tap(second.x, second.y);
  await page.touchscreen.tap(second.x, second.y);
  await text().waitFor();
  await type("X");
  await done();
  assert.equal(contentOf(id), "Phone\n\nfirst paragraph here\n\nthe seXcond line of words");
});

test("on a phone scrolling between two taps at the same screen spot does not edit", async () => {
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const lines = Array.from({ length: 40 }, (_, index) => `line ${index} of words`).join("\n\n");
  await read(create(`Scroll\n\n${lines}`));

  const spot = await pointIn("line 5");
  await page.touchscreen.tap(spot.x, spot.y);
  await page.evaluate(() => window.scrollBy(0, 200));
  await page.touchscreen.tap(spot.x, spot.y);
  assert.equal(await text().count(), 0);
});
