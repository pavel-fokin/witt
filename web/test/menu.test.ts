/** Checks the menu of a page in Chrome, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, openPage, page, read, text, type } from "./helpers.ts";

const menu = () => page.getByRole("group", { name: "Note actions" });
const open = async () => {
  await page.getByRole("button", { name: "More actions" }).click();
  // Until the sheet stands.
  await menu().evaluate((element) => Promise.all(element.getAnimations({ subtree: true }).map((animation) => animation.finished)));
};
const lastBottom = async () => {
  const box = (await menu().getByRole("button", { name: "Delete" }).boundingBox())!;
  return box.y + box.height;
};

test("on a phone the menu is a sheet at the bottom, and a tap beside it presses nothing on the page", async () => {
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await read(create("Sheet\n\n- [ ] a to-do"));
  const box = (await page.getByRole("checkbox").boundingBox())!;

  await open();
  const bottom = await lastBottom();
  assert.ok(bottom > 780 && bottom <= 844, `the last action ends at ${bottom}`);

  await page.touchscreen.tap(box.x + box.width / 2, box.y + box.height / 2);
  await menu().waitFor({ state: "hidden" });
  assert.equal(await page.getByRole("checkbox").isChecked(), false);
});

test("on a low narrow screen the sheet scrolls to its last action, and leaves room to tap beside it", async () => {
  await openPage({ viewport: { width: 667, height: 375 }, hasTouch: true, isMobile: true });
  await read(create("Low\n\ntext"));

  await open();
  assert.ok((await menu().getByRole("button", { name: "Edit", exact: true }).boundingBox())!.y >= 0);
  await menu().getByRole("button", { name: "Delete" }).scrollIntoViewIfNeeded();
  assert.ok((await lastBottom()) <= 375);

  await page.touchscreen.tap(330, 20);
  await menu().waitFor({ state: "hidden" });
  assert.equal(await text().count(), 0);
});

test("on a phone Edit in the menu goes on from the first line seen", async () => {
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const id = create(`Place\n\n${Array.from({ length: 80 }, (_, index) => `line ${index} of words`).join("\n\n")}`);
  await read(id);
  await page.evaluate(() => scrollTo(0, 1500));

  await open();
  // Playwright scrolls the page as it presses a button of the header.
  const top = await page.evaluate(() => scrollY);
  assert.ok(top > 500);
  await menu().getByRole("button", { name: "Edit", exact: true }).tap();
  await text().waitFor();
  assert.ok(Math.abs((await page.evaluate(() => scrollY)) - top) < 60);
  await type("Z");
  await done();
  const line = contentOf(id).split("\n\n").findIndex((part) => part.includes("Z"));
  assert.ok(line > 10 && line < 60, `typed in line ${line}`);
});

test("on a wide screen the menu is a card under its button", async () => {
  await openPage({ viewport: { width: 1200, height: 800 } });
  await read(create("Card\n\ntext"));

  await open();
  const button = (await page.getByRole("button", { name: "More actions" }).boundingBox())!;
  const card = (await menu().boundingBox())!;
  assert.ok(card.y >= button.y + button.height && card.y < button.y + button.height + 12);
  assert.ok(card.width < 220);
});
