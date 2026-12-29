/** Checks in Chrome that a list has an address by its tags: what is a step back from it, what a reload keeps, and which list a note leads back to. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { create, page, read, site } from "./helpers.ts";
import { back, button, chip, desktop, dialog, fill, focusIs, heading, phone, places, scrolled, tag } from "./list-helpers.ts";

const note = (title: string) => page.getByRole("navigation", { name: "Notes" }).getByRole("link", { name: title, exact: true });
const opened = () => page.locator("article .note-text").waitFor();
const isAt = (at: number) => page.waitForFunction((at) => window.scrollY === at, at);
const entries = () => page.evaluate(() => history.length);

test("a choice in the panel is a step, and a step back returns to the list before it and its place", async () => {
  fill([[30, "steps"], [30, "arrows"]]);
  await desktop();
  await page.goto(site);
  await tag("steps").click();
  await heading("30 notes").waitFor();
  assert.equal(page.url(), `${site}/?tags=steps`);
  await note("steps 2").scrollIntoViewIfNeeded();
  const at = await scrolled();
  assert.ok(at > 0);

  await tag("arrows").click();
  await chip("Remove arrows").waitFor();
  assert.equal(await scrolled(), 0);
  // The same list again is no step.
  const before = await entries();
  await tag("arrows").click();
  assert.equal(await entries(), before);

  await page.goBack();
  await chip("Remove steps").waitFor();
  await isAt(at);
  await page.goBack();
  await heading("All notes").waitFor();
  await page.goForward();
  await chip("Remove steps").waitFor();
  await page.goForward();
  await chip("Remove arrows").waitFor();
});

test("a chip changes the address and is no step", async () => {
  fill([[3, "wide narrow"], [2, "wide"]]);
  await phone();
  await page.goto(site);
  await button().click();
  await tag("wide").click();
  await focusIs("5 notes");
  const before = await entries();
  await chip(/and narrow,/).click();
  await heading("3 notes").waitFor();
  assert.equal(page.url(), `${site}/?tags=wide,narrow`);
  assert.equal(await entries(), before);

  await page.goBack();
  await heading("All notes").waitFor();
  assert.equal(page.url(), `${site}/`);
  assert.equal(await chip(/^Remove/).count(), 0);
});

test("a note leads back to the list it was opened from, also after a tag in it, a reload and the history", async () => {
  fill([[3, "origin aside"]]);
  await desktop();
  await page.goto(site);
  await tag("origin").click();
  await note("origin aside 1").click();
  await opened();
  await page.locator("article").getByRole("link", { name: "#aside" }).click();
  await chip("Remove aside").waitFor();
  assert.equal(await chip(/^Remove/).count(), 1);

  await page.goBack();
  await opened();
  assert.equal(await back("Notes").getAttribute("href"), "/?tags=origin");
  await page.reload();
  await opened();
  assert.equal(await back("Notes").getAttribute("href"), "/?tags=origin");
  assert.equal(await tag("origin").getAttribute("aria-current"), "true");
  await back("Notes").click();
  await chip("Remove origin").waitFor();

  // A note opened by its own address was opened from no list.
  await read(create("By itself\n\n#origin"));
  assert.equal(await back().getAttribute("href"), "/");
});

test("a footnote keeps the list that a note leads back to", async () => {
  fill([[7, "foot"]]);
  create("Footnote\n\nText[^1] #foot\n\n[^1]: The end");
  await desktop();
  await page.goto(`${site}/?tags=foot`);
  await note("Footnote").click();
  await opened();
  await page.locator("article sup a").click();
  await page.waitForURL(/#/);
  await tag("foot").and(page.locator("[aria-current=true]")).waitFor();
  assert.equal(await back("Notes").getAttribute("href"), "/?tags=foot");
});

test("a step back to another list closes the panel and the dialog of a new view", async () => {
  fill([[8, "under"]]);
  await phone();
  await page.goto(site);
  const choose = async () => {
    await button().click();
    await tag("under").click();
    await focusIs("8 notes");
  };
  await choose();
  await button().click();
  await page.goBack();
  await dialog().waitFor({ state: "hidden" });
  await heading("All notes").waitFor();

  await choose();
  await page.getByRole("button", { name: "Save view" }).click();
  await page.goBack();
  await heading("All notes").waitFor();
  assert.equal(await page.locator("dialog[open]").count(), 0);
});

test("a deleted note leads back to its list too", async () => {
  fill([[2, "deleting"]]);
  await desktop();
  await page.goto(`${site}/?tags=deleting`);
  await note("deleting 1").click();
  await opened();
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).first().click();
  await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click();
  await heading("1 note").waitFor();
  assert.equal(page.url(), `${site}/?tags=deleting`);
});

test("a reload keeps the chosen tags, and an address opens its list", async () => {
  fill([[2, "kept идея"], [1, "kept"]]);
  create("No tag at all");
  await desktop();
  await page.goto(site);
  await tag("kept").click();
  await chip(/and идея,/).click();
  await page.reload();
  await heading("2 notes").waitFor();
  assert.equal(await chip(/^Remove/).count(), 2);

  await tag("Untagged").click();
  await chip("Remove Untagged").waitFor();
  assert.equal(page.url(), `${site}/?untagged`);
  await page.reload();
  await chip("Remove Untagged").waitFor();

  await page.goto(`${site}/?tags=Kept,,%20kept,g%22one`);
  await page.getByText("No notes match").waitFor();
  assert.equal(await chip(/^Remove/).count(), 2);
  await chip('Remove g"one').click();
  await heading("3 notes").waitFor();
});

test("the name of the app leads to all notes", async () => {
  fill([[2, "logo"]]);
  await desktop();
  await page.goto(`${site}/?tags=logo`);
  await heading("2 notes").waitFor();
  await page.getByRole("link", { name: "witt", exact: true }).click();
  await heading("All notes").waitFor();
  assert.equal(await places().locator("[aria-current=true]").textContent().then((text) => text!.startsWith("All notes")), true);
  await page.goBack();
  await chip("Remove logo").waitFor();
});

test("a choice asks the server nothing, and what it cuts short is asked for again", async () => {
  fill([[7, "instant"]]);
  await desktop();
  await page.goto(site);
  await heading("All notes").waitFor();
  await page.route("**/api/**", () => {});
  // At once, though the server does not answer.
  assert.equal(await tag("instant").evaluate((row: HTMLElement) => (row.click(), document.querySelector("h1")!.textContent)), "7 notes");
  await page.unroute("**/api/**");

  // A load that hangs, and one more after the choice.
  const asked = () => page.waitForRequest(/api\/views/, { timeout: 6000 });
  await page.route("**/api/views", () => {}, { times: 1 });
  await asked();
  const again = page.waitForRequest(/api\/views/, { timeout: 1000 });
  await page.getByRole("link", { name: "witt", exact: true }).click();
  await again;
});
