/** Checks in Chrome how a note enters editing from reading, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, onWord, openPage, page, read, text, type } from "./helpers.ts";

test("a single click and selecting text stay in reading; a double click edits at that place", async () => {
  const id = create("Read\n\nthe second line of words");
  await read(id);

  const start = await onWord("second", false, 0);
  const inside = await onWord("second");
  const end = await onWord("line", false, 3);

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
  const { x, y } = await onWord("second");
  const menu = page.getByRole("group", { name: "Note actions" });

  await page.getByRole("button", { name: "More actions" }).click();
  assert.equal(await menu.isVisible(), true);
  await page.mouse.dblclick(x, y);
  assert.equal(await menu.isVisible(), false);
  assert.equal(await text().count(), 0);

  await page.mouse.dblclick(x, y);
  await text().waitFor();
});

test("a double click that starts on a menu over the text does not start editing", async () => {
  await openPage({ viewport: { width: 800, height: 800 }, permissions: ["clipboard-read", "clipboard-write"] });
  await read(create(`Over\n\n${"many words in a long line ".repeat(200)}`));
  const { x, y } = await onWord("many");
  // A click on the text before it does not count.
  await page.mouse.click(x, y);

  for (const name of ["Copy text", "Find in note"]) {
    await page.getByRole("button", { name: "More actions" }).click();
    const box = (await page.getByRole("button", { name }).boundingBox())!;
    const at = [box.x + 20, box.y + box.height / 2] as const;
    await page.mouse.dblclick(...at, { delay: 50 });
    assert.equal(await page.evaluate(([x, y]) => !!document.elementFromPoint(x, y)?.closest("article"), at), true);
    assert.equal(await text().count(), 0);
  }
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

  assert.equal(await page.locator("article").evaluate((article) => getComputedStyle(article.parentElement!).touchAction), "manipulation");

  const first = await onWord("first");
  const second = await onWord("second");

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

  const spot = await onWord("line 5");
  await page.touchscreen.tap(spot.x, spot.y);
  await page.evaluate(() => window.scrollBy(0, 200));
  await page.touchscreen.tap(spot.x, spot.y);
  assert.equal(await text().count(), 0);
});
