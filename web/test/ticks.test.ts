/** Checks in Chrome how the to-dos of a note are ticked while it is read, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, onWord, openPage, page, press, read, text } from "./helpers.ts";

const box = (name: string) => page.getByRole("checkbox", { name, exact: true });
const revisions = (id: string) => cli(["history", id]).split("\n").length;
const saved = () => page.waitForResponse((response) => response.request().method() === "PUT");

test("ticks are seen at once, saved together after a pause, and change nothing else", async () => {
  const before = "Todo\n\n* [ ]  buy *milk*\n   1) [X] nested\n\n> + [ ] quoted [link](https://example.com)\n\n- [ ] loose\n\n  more\n\n- plain [ ]";
  const id = create(before);
  await read(id);
  const answer = saved();

  await box("buy milk").click();
  await box("nested").click();
  await box("quoted link").click();
  await page.getByRole("checkbox", { name: /^loose/ }).click();
  assert.equal(await box("buy milk").isChecked(), true);
  assert.equal(await box("nested").isChecked(), false);
  assert.equal(contentOf(id), before);
  assert.equal(await page.getByRole("checkbox").count(), 4);

  await answer;
  assert.equal(
    contentOf(id),
    "Todo\n\n* [x]  buy *milk*\n   1) [ ] nested\n\n> + [x] quoted [link](https://example.com)\n\n- [x] loose\n\n  more\n\n- plain [ ]",
  );
  assert.equal(revisions(id), 2);

  // The next ones go on from what was saved.
  const next = saved();
  await box("nested").focus();
  await press("Space");
  await next;
  assert.match(contentOf(id), /\[x\] {2}buy \*milk\*\n {3}1\) \[x\] nested/);
  assert.equal(revisions(id), 3);
});

test("a tick finds its box also after a link definition and over a line break", async () => {
  const id = create("Todo\n\n- [x]: /u\n  [ ] task\n- [\n  ] other\n- [ ] ![a photo](/icon-192.png)");
  await read(id);
  const answer = saved();
  for (const name of ["task", "other", "a photo"]) await box(name).click();
  await answer;
  assert.equal(contentOf(id), "Todo\n\n- [x]: /u\n  [x] task\n- [x] other\n- [x] ![a photo](/icon-192.png)");
});

test("a tick taken back at once is no revision", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await box("one").dblclick();
  assert.equal(await box("one").isChecked(), false);
  assert.equal(await text().count(), 0);
  await page.waitForTimeout(3300);
  assert.equal(revisions(id), 1);
});

test("a tick is saved at once on a move to another page and when the page is closed", async () => {
  const id = create("Todo\n\n- [ ] one\n- [ ] two");
  await read(id);
  await box("one").click();
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("link", { name: "History" }).click();
  await page.waitForURL(/revisions/);
  assert.match(contentOf(id), /\[x\] one\n- \[ \] two/);
  assert.equal(await page.getByRole("checkbox", { disabled: true }).count(), 2);

  await read(id);
  await box("two").click();
  await page.goto("about:blank");
  await page.waitForTimeout(300);
  assert.match(contentOf(id), /\[x\] one\n- \[x\] two/);

  // It leaves no draft, which would open the editor.
  await read(id);
  assert.equal(await text().count(), 0);
});

test("a review of the changes of agents shows the boxes but does not tick them", async () => {
  const id = create("Todo\n\n- [ ] one\n- [ ] two");
  await read(id);
  cli(["write", id], "Todo\n\n- [ ] one\n- [ ] two\n- [ ] three", "Claude");
  await box("three").waitFor();
  await box("one").click();
  await page.getByRole("button", { name: /1 change/ }).click();
  await page.locator("[data-new]").first().waitFor();
  assert.equal(await page.getByRole("checkbox", { disabled: true }).count(), 3);
  await page.waitForFunction(() => document.querySelector<HTMLInputElement>("article input")!.checked);
  assert.match(contentOf(id), /\[x\] one/);
});

test("the text of a to-do stands where that of any item does, read and edited, and a press beside the box ticks it", async () => {
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const id = create("Todo\n\n- plain item\n\n1. [ ] first thing that is long enough to go on in another line of the phone\n2. [x] second\n\nlast words");
  await read(id);
  const words = ["plain", "first", "second", "last"];
  const places = () => Promise.all(words.map((word) => onWordIn(word)));
  const reading = await places();
  assert.equal(reading[0].x, reading[1].x);
  assert.equal(reading[1].x, reading[2].x);

  const { x, y, width, height } = (await page.getByRole("checkbox", { name: /^first/ }).boundingBox())!;
  await page.touchscreen.tap(x + width + 5, y + height + 7);
  assert.equal(await page.getByRole("checkbox", { name: /^first/ }).isChecked(), true);

  const { x: tapX, y: tapY } = await onWord("last");
  await page.touchscreen.tap(tapX, tapY);
  await page.touchscreen.tap(tapX, tapY);
  await text().waitFor();
  assert.deepEqual(await places(), reading);
});

/** Where a word starts, in the note that is read or edited. */
const onWordIn = (word: string) =>
  page.evaluate((word) => {
    const walker = document.createTreeWalker(document.querySelector(".note-text")!, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const node = walker.currentNode as Text;
      const index = node.data.search(new RegExp(`\\b${word}`));
      if (index === -1) continue;
      const range = new Range();
      range.setStart(node, index);
      range.setEnd(node, index + 1);
      const { x, y } = range.getBoundingClientRect();
      return { x: Math.round(x), y: Math.round(y) };
    }
    throw new Error(`No ${word}`);
  }, word);
