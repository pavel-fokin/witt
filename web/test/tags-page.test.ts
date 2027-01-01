/** Checks in Chrome the page of all tags and the tags that the search finds by name, and the way from both to the notes and back, as a person sees them. */
import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import { cli, create, page, press, read, site, type } from "./helpers.ts";
import { back, button, chip, desktop, dialog, fill, focusIs, heading, phone, places, scrolled, tag, tagsPlace } from "./list-helpers.ts";

const names = () => page.getByRole("list", { name: "Tags" }).getByRole("link").evaluateAll((rows) => rows.map((row) => row.firstElementChild!.textContent));
const note = (title: string) => page.getByRole("navigation", { name: "Notes" }).getByRole("link", { name: title, exact: true });
const opened = () => page.locator("article .note-text").waitFor();
const option = (name: string | RegExp) => page.getByRole("dialog", { name: "Search" }).getByRole("option", { name });
const search = async (typed: string) => {
  await press("ControlOrMeta+k");
  await focusIs("Search notes or tags");
  await type(typed);
};

// Each test has only its own notes.
beforeEach(async () => {
  for (const line of cli(["search"]).split("\n").filter(Boolean)) await page.request.delete(`${site}/api/notes/${line.split("\t")[0]}`);
});

test("the hosted page keeps the ChatGPT instructions after sign-up and after the first note", async () => {
  await page.goto(site);
  await heading("No notes yet").waitFor();
  const connect = page.getByText("Connect ChatGPT");
  assert.equal(await connect.count(), 0);

  const host = "https://witt.example";
  await page.route(`${host}/**`, async (route) => {
    const response = await page.request.get(site + new URL(route.request().url()).pathname);
    await route.fulfill({ response });
  });
  // HTTPS alone does not mean this server accepts connections from ChatGPT.
  const metadata = `${host}/.well-known/oauth-protected-resource/mcp`;
  const answered = page.waitForResponse(metadata);
  await page.goto(host);
  await answered;
  assert.equal(await connect.count(), 0);

  await page.route(metadata, (route) => route.fulfill({ json: { resource: `${host}/mcp` } }));
  await page.reload();
  await connect.click();
  await page.getByText(`${host}/mcp`).waitFor();
  await page.getByText("Save this to witt with the tag #idea.").waitFor();
  create("First note");
  await page.goto(`${host}/settings/access`);
  await connect.click();
  await page.getByText(`${host}/mcp`).waitFor();
});

test("the panel says how many tags there are, and the page shows them, the most used first", async () => {
  await desktop();
  await page.goto(site);
  await places().waitFor();
  assert.equal(await tagsPlace().count(), 0);

  fill([[3, "often both"], [1, "often"], [1, "another"]]);
  create("Without a tag");
  await tagsPlace().waitFor();
  assert.equal(await tagsPlace().textContent(), "Tags3 tags");
  assert.equal(await places().getByRole("button").count(), 1);

  await tagsPlace().click();
  await heading("Tags").waitFor();
  assert.deepEqual(await names(), ["#often", "#both", "#another"]);
  assert.equal(await tag("often").textContent(), "#often4 notes");

  await tag("Untagged").click();
  await chip("Remove Untagged").waitFor();
  await note("Without a tag").waitFor();
});

test("the first note makes Tags available even before the first tag", async () => {
  create("From ChatGPT");
  await desktop();
  await page.goto(site);
  await tagsPlace().click();
  await tag("Untagged").waitFor();
  await page.getByText("Write #idea in a note").waitFor();
  assert.equal(await tagsPlace().textContent(), "Tags0 tags");
});

test("on a phone the focus goes to the heading of the page, and a note leads back to its list", async () => {
  create(Array.from({ length: 40 }, (_, i) => `#many${i}`).join(" "));
  fill([[2, "zz-last"]]);
  await phone();
  await page.goto(site);
  await button().tap();
  await tagsPlace().tap();
  await dialog().waitFor({ state: "hidden" });
  await focusIs("Tags");

  await tag("many39").scrollIntoViewIfNeeded();
  const at = await scrolled();
  assert.ok(at > 0);
  await tag("many39").tap();
  await focusIs("1 note");
  assert.equal(await scrolled(), 0);
  await page.goBack();
  await heading("Tags").waitFor();
  await page.waitForFunction((at) => window.scrollY === at, at);

  await tag("zz-last").tap();
  await note("zz-last 1").tap();
  await opened();
  await back("Notes").tap();
  await chip("Remove zz-last").waitFor();
  assert.equal(page.url(), `${site}/?tags=zz-last`);
});

test("the search offers the lists of the tags that start so, and Enter still opens the first note", async () => {
  fill([[3, "resa"], [2, "resb"], [1, "resc"], [1, "resd"]]);
  create("Other\n\n#unres");
  const id = create("From here\n\ntext");
  await desktop();
  await read(id);

  await search("#RES");
  await option("#resa 3 notes").waitFor();
  await option(/^resa 2/).waitFor();
  const tags = await page.getByRole("option").filter({ hasText: /^#/ }).allInnerTexts();
  assert.deepEqual(tags.map((text) => text.split(/\s/)[0]), ["#resa", "#resb", "#resc"]);
  // The arrow goes up from the first note to the tag over it.
  assert.ok(!(await page.locator("[role=option][aria-selected=true]").innerText()).startsWith("#"));
  await press("ArrowUp");
  await option("#resc 1 note").and(page.locator("[aria-selected=true]")).waitFor();
  await press("ArrowUp");
  await press("ArrowUp");
  await press("ArrowUp");
  await press("Enter");
  await focusIs("3 notes");
  assert.equal(page.url(), `${site}/?tags=resa`);

  // A step back returns to the note, with the search as it was.
  await page.goBack();
  await opened();
  await option("#resa 3 notes").and(page.locator("[aria-selected=true]")).waitFor();

  await read(id);
  await search("resd");
  await option("#resd 1 note").waitFor();
  await option(/^resd 0/).waitFor();
  await press("Enter");
  await opened();
  await page.getByText("resd 0").first().waitFor();
});

test("a tag reached by the arrows before the notes come stays the one that Enter opens", async () => {
  fill([[2, "early"]]);
  await desktop();
  await page.goto(site);
  await heading("All notes").waitFor();
  let answer = () => {};
  const held = new Promise<void>((resolve) => (answer = resolve));
  await page.route("**/api/notes?q=*", async (route) => {
    await held;
    await route.continue();
  });
  await search("early");
  // There is nothing below the first note yet.
  await press("ArrowDown");
  await press("ArrowUp");
  answer();
  await option(/^early 1/).waitFor();
  await press("Enter");
  await chip("Remove early").waitFor();
  await page.unroute("**/api/notes?q=*");
});

test("where no note is found Enter opens the first tag, and in a list the heading takes the focus", async () => {
  fill([[2, "apart"], [3, "zone"], [1, "zoned"]]);
  await desktop();
  await page.goto(site);
  await note("apart 1").focus();
  await search("apart");
  await page.getByRole("group", { name: "Tags" }).getByRole("button", { name: "apart" }).click();
  await page.getByRole("combobox", { name: "Search notes or tags" }).fill("zone");
  await page.getByRole("status").filter({ hasText: "No notes match" }).waitFor();
  await option("#zone 3 notes").and(page.locator("[aria-selected=true]")).waitFor();
  await press("Enter");
  await focusIs("3 notes");
  await chip("Remove zone").waitFor();
});

test("the arrow down before the notes come leaves the first note chosen", async () => {
  fill([[2, "soon"]]);
  await desktop();
  await page.goto(site);
  await heading("All notes").waitFor();
  await search("soon");
  await press("ArrowDown");
  await option(/^soon 1/).and(page.locator("[aria-selected=true]")).waitFor();
});
