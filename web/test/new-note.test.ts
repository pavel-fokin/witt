/** Checks in Chrome that a new note opens with the tags chosen in the list, as a person sees it. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, page, press, site, text, type } from "./helpers.ts";
import { button, chip, desktop, fill, heading, phone, tag } from "./list-helpers.ts";

const newNote = () => page.getByRole("link", { name: "New note" });
const written = async () => (await text().innerText()).trim();
const placeholder = () => text().evaluate((box) => getComputedStyle(box.firstElementChild!, "::before").content);
const idOf = () => page.url().split("/").at(-1)!;
const count = async () => ((await (await page.context().request.get(`${site}/api/notes`)).json()) as unknown[]).length;

test("a note made from the list has the chosen tags in its last line, and is then in the list", async () => {
  fill([[2, "work plan"]]);
  for (const device of [desktop, phone]) {
    await device();
    await page.goto(site);
    if (device === phone) await button().click();
    await tag("work").click();
    await chip(/^Narrow to work and plan/).click();
    await newNote().click();
    await text().waitFor();
    assert.equal(await written(), "#work #plan");
    assert.match(await placeholder(), /^"Write here/);

    await type("Title");
    assert.equal(await placeholder(), "none");
    await press("Enter");
    await type("and text");
    await done();
    assert.equal(contentOf(idOf()), "Title\n\nand text\n\n#work #plan");
    await page.getByRole("link", { name: /^Back to/ }).click();
    await page.getByRole("link", { name: /^Title/ }).first().waitFor();
    await chip("Remove plan").waitFor();
  }
});

test("a note with nothing but the given tags is not saved", async () => {
  fill([[1, "alone other"]]);
  await desktop();
  await page.goto(site);
  await tag("alone").click();
  await chip(/^Narrow to alone and other/).click();
  const before = await count();

  const leave = [
    () => page.getByRole("button", { name: "Done" }).click(),
    () => page.getByRole("link", { name: /^Back to/ }).click(),
    async () => {
      await page.evaluate(() => window.dispatchEvent(new Event("blur")));
      await press("Escape");
    },
    // With one of the tags taken out, and with all of the text.
    async () => {
      await press("ArrowDown");
      await press("End");
      for (const _ of " #other") await press("Backspace");
      assert.equal(await written(), "#alone");
      await press("Escape");
    },
    async () => {
      await press("ControlOrMeta+a");
      await press("Backspace");
      assert.equal(await written(), "");
      assert.match(await placeholder(), /^"Write here/);
      await press("Escape");
    },
  ];
  for (const go of leave) {
    await newNote().click();
    await text().waitFor();
    assert.equal(await written(), "#alone #other");
    await go();
    await heading("1 note").waitFor();
    assert.equal(await count(), before);
  }
});

test("the placeholder does not lie over the tags once the empty line is gone", async () => {
  fill([[1, "over"]]);
  await desktop();
  await page.goto(site);
  await tag("over").click();
  await newNote().click();
  await text().waitFor();
  await press("Delete");
  assert.equal(await text().locator("p").first().innerText(), "#over");
  assert.equal(await placeholder(), "none");
});

test("a new note is empty from all notes, from the untagged ones and from an open note", async () => {
  create("From here\n\n#opened");
  create("No tags at all");
  await desktop();
  await page.goto(site);
  for (const name of ["All notes", "Untagged"]) {
    await tag(name).click();
    await newNote().click();
    await text().waitFor();
    assert.equal(await written(), "");
    await press("Escape");
    await newNote().waitFor();
  }

  await tag("opened").click();
  await page.getByRole("link", { name: /^From here/ }).click();
  await page.locator("article .note-text").waitFor();
  await newNote().click();
  await text().waitFor();
  assert.equal(await written(), "");
});

test("an unfinished new note opens as it was left, without the tags chosen now", async () => {
  fill([[1, "first"], [1, "second"]]);
  await desktop();
  await page.goto(site);
  await tag("first").click();
  await newNote().click();
  await text().waitFor();
  await type("Unfinished");
  // As if the tab was closed: nothing is saved, and the draft stays.
  await page.goto(site);
  await tag("second").click();
  await newNote().click();
  await text().waitFor();
  assert.match(await written(), /^Unfinished\s+#first$/);
  // The caret is after what was written, and not after the tag.
  await type(" title");
  await done();
  assert.equal(contentOf(idOf()), "Unfinished title\n\n#first");
});
