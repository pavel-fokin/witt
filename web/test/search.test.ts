/** Checks in Chrome the ways to the search and to a new note, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, create, edit, page, press, read, site, text, type } from "./helpers.ts";
import { boxOf, button, desktop, dialog, focusIs, heading, moreTags, phone, places, shortcut, tag } from "./list-helpers.ts";

const search = () => page.getByRole("dialog", { name: "Search" });
const searchField = () => page.getByRole("combobox", { name: "Search notes" });
const searchRow = () => page.getByRole("button", { name: "Search", exact: true });
const panelSearch = () => dialog().getByRole("button", { name: "Search" });
const headerSearch = () => page.locator("main header").getByRole("button", { name: "Search" });
const newNote = () => page.getByRole("link", { name: "New note" });

test("the Search row of the docked panel opens the search, and no page header has a search button beside it", async () => {
  const id = create("Rowfound\n\ntext");
  await desktop();
  await page.route(`**/api/notes/${id}`, (route) => route.fulfill({ status: 500 }));
  for (const [path, title] of [["/", "All notes"], ["/nowhere", "Not found"], [`/notes/${id}`, "Something went wrong"]]) {
    await page.goto(`${site}${path}`);
    await heading(title).waitFor();
    await searchRow().waitFor();
    assert.equal(await headerSearch().count(), 0, title);
  }
  await page.unroute(`**/api/notes/${id}`);
  await read(id);
  assert.equal(await headerSearch().count(), 0);

  const mac = process.platform === "darwin";
  assert.equal(await searchRow().getAttribute("aria-keyshortcuts"), mac ? "Meta+K" : "Control+K");
  // The key is for the eyes only.
  const key = searchRow().locator("kbd");
  assert.equal(await key.innerText(), mac ? "⌘K" : "Ctrl+K");
  assert.equal(await key.getAttribute("aria-hidden"), "true");
  assert.ok((await boxOf(searchRow())).y < (await boxOf(tag("All notes"))).y);

  await searchRow().click();
  await search().waitFor();
  await focusIs("Search notes");
  await press("Escape");
  await search().waitFor({ state: "hidden" });
});

test("an edit has the focus back after a search opened from the panel", async () => {
  const id = create("Searched meanwhile\n\nbefore");
  await desktop();
  await edit(id);
  await type(" and");
  await searchRow().click();
  await focusIs("Search notes");
  await press("Escape");
  await search().waitFor({ state: "hidden" });
  await type(" after");
  assert.match(await text().innerText(), /before and after/);
});

test("the Search row stays in place while the tags scroll", async () => {
  create(`Many\n\n${Array.from({ length: 60 }, (_, i) => `#still${i}`).join(" ")}`);
  await desktop();
  await page.goto(site);
  await moreTags().click();
  const before = await boxOf(searchRow());
  await places().evaluate((nav) => (nav.scrollTop = nav.scrollHeight));
  assert.ok((await places().evaluate((nav) => nav.scrollTop)) > 0);
  assert.deepEqual(await boxOf(searchRow()), before);
});

test("on a phone Search closes the panel and opens the search, ready to type", async () => {
  const id = create("Phonefound\n\ntext");
  await phone();
  await page.goto(site);
  await heading("All notes").waitFor();

  // The header of the list has a button of its own, which has the focus back.
  await headerSearch().tap();
  await search().waitFor();
  await focusIs("Search notes");
  await press("Escape");
  await search().waitFor({ state: "hidden" });
  await focusIs("Search");

  // Also when the panel was opened by the shortcut, with the focus elsewhere.
  for (const open of [() => button().click(), async () => (await newNote().focus(), await shortcut())]) {
    await open();
    await dialog().waitFor();
    assert.ok(await panelSearch().locator("kbd").isHidden());

    await panelSearch().tap();
    await type("phonef");
    await dialog().waitFor({ state: "hidden" });
    await focusIs("Search notes");
    assert.equal(await searchField().inputValue(), "phonef");

    await press("Escape");
    await search().waitFor({ state: "hidden" });
    assert.equal(await dialog().count(), 0);
    await focusIs("Panel");
  }

  await button().click();
  await panelSearch().tap();
  await type("phonefound");
  await search().getByRole("status").filter({ hasText: "1 note" }).waitFor();
  await search().getByRole("option", { name: /^Phonefound/ }).tap();
  await page.locator("article .note-text").waitFor();
  assert.ok(page.url().endsWith(`/notes/${id}`));
  assert.equal(await dialog().count(), 0);
  await search().waitFor({ state: "hidden" });
});

test("an open note starts a new one, on a desktop and a phone", async () => {
  const id = create("From here\n\ntext");
  for (const device of [desktop, phone]) {
    await device();
    await read(id);
    assert.ok((await boxOf(newNote())).x < (await boxOf(page.getByRole("button", { name: "More actions" }))).x);
    await newNote().click();
    await text().waitFor();
    assert.ok(page.url().endsWith("/new"));
    // Not while editing.
    assert.equal(await newNote().count(), 0);
  }
});

test("the editor, the trash and the history have no link for a new note", async () => {
  const id = create("No link\n\nfirst");
  cli(["write", id], "No link\n\nsecond");
  for (const device of [desktop, phone]) {
    await device();
    await edit(id);
    assert.equal(await newNote().count(), 0);

    await page.goto(`${site}/trash`);
    await heading("Recently deleted").waitFor();
    assert.equal(await newNote().count(), 0);

    await page.goto(`${site}/notes/${id}/revisions`);
    await page.getByRole("heading", { name: "History" }).waitFor();
    assert.equal(await newNote().count(), 0);
  }
});
