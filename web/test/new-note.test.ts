/** Checks in Chrome that a new note opens with the tags chosen in the list, as a person sees it. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, page, press, site, text, type } from "./helpers.ts";
import { button, chip, desktop, fill, heading, openTag, phone, place } from "./list-helpers.ts";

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
    await openTag("work");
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
    assert.equal(contentOf(idOf()), "Title\nand text\n\n#work #plan");
    await page.getByRole("link", { name: /^Back to/ }).click();
    await page.getByRole("link", { name: /^Title/ }).first().waitFor();
    await chip("Remove plan").waitFor();
  }
});

test("a note with nothing but the given tags is not saved", async () => {
  fill([[1, "alone other"]]);
  await desktop();
  await page.goto(site);
  await openTag("alone");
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
  await openTag("over");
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
  for (const open of [() => place("All notes").click(), () => openTag("Untagged")]) {
    await open();
    await newNote().click();
    await text().waitFor();
    assert.equal(await written(), "");
    await press("Escape");
    await newNote().waitFor();
  }

  await openTag("opened");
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
  await openTag("first");
  await newNote().click();
  await text().waitFor();
  await type("Unfinished");
  // As if the tab was closed: nothing is saved, and the draft stays.
  await page.goto(site);
  await openTag("second");
  await newNote().click();
  await text().waitFor();
  assert.match(await written(), /^Unfinished\s+#first$/);
  // The caret is after what was written, and not after the tag.
  await type(" title");
  await done();
  assert.equal(contentOf(idOf()), "Unfinished title\n\n#first");
});

/** Holds what the next page loads until it is let go. */
const holdLoading = async () => {
  let release!: (status?: number) => void;
  const held = new Promise<number | undefined>((resolve) => (release = resolve));
  await page.route("**/api/user", async (route) => {
    const status = await held;
    await (status ? route.fulfill({ status, json: {} }) : route.continue());
  });
  return release;
};
const inKeyboardField = () => page.evaluate(() => document.activeElement?.id === "keyboard-field");

test("on a phone a press on New note opens the keyboard at once, and the text takes it over", async () => {
  const id = create("Pressed from here");
  await phone();
  for (const path of ["/", `/notes/${id}`]) {
    await page.goto(site + path);
    await newNote().waitFor();
    const release = await holdLoading();
    await newNote().tap();
    assert.equal(await inKeyboardField(), true);

    release();
    await text().waitFor();
    await type("Typed");
    assert.equal(await written(), "Typed");
    await page.unroute("**/api/user");
    await page.evaluate(() => localStorage.clear());
  }
});

test("so does the button of a list with no notes", async () => {
  await phone();
  await page.route("**/api/notes*", (route) => route.fulfill({ json: [] }));
  await page.goto(site);
  await page.getByRole("heading", { name: "No notes yet" }).waitFor();
  const release = await holdLoading();
  await newNote().filter({ hasText: "New note" }).tap();
  assert.equal(await inKeyboardField(), true);
  release();
  await text().waitFor();
  await type("Typed");
  assert.equal(await written(), "Typed");
});

test("the keyboard closes when another page opens instead of the new note", async () => {
  create("Pressed instead");
  await phone();
  await page.goto(site);
  const release = await holdLoading();
  await newNote().tap();
  await page.getByRole("link", { name: /^Pressed instead/ }).first().tap();
  release();
  await page.locator("article .note-text").waitFor();
  await page.waitForFunction(() => document.activeElement === document.body);
});

test("the keyboard closes when the new note does not open", async () => {
  create("Still here");
  await phone();
  await page.goto(site);
  const release = await holdLoading();
  await newNote().tap();
  assert.equal(await inKeyboardField(), true);
  release(400);
  await page.getByRole("link", { name: "Go home" }).waitFor();
  await page.waitForFunction(() => document.activeElement === document.body);
});

test("with a mouse a press on New note leaves the keyboard field alone", async () => {
  create("With a mouse");
  await desktop();
  await page.goto(site);
  const release = await holdLoading();
  await newNote().click();
  assert.equal(await inKeyboardField(), false);
  release();
  await text().waitFor();
  await type("Typed");
  assert.equal(await written(), "Typed");
});
