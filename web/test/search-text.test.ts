/** Checks in Chrome the search by text: what it finds and shows, where a found note opens, and the way back to what was found. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, create, done, edit, page, press, read, site, text, type } from "./helpers.ts";
import { back, button, desktop, dialog, focusIs, heading, phone, scrolled } from "./list-helpers.ts";
import { paragraphs } from "./review-helpers.ts";

const search = () => page.getByRole("dialog", { name: "Search" });
const field = () => page.getByRole("combobox", { name: "Search notes or tags" });
const status = (text: string | RegExp) => search().getByRole("status").filter({ hasText: text }).waitFor();
const option = (name: string | RegExp) => search().getByRole("option", { name });
const titles = () => search().getByRole("option").evaluateAll((rows) => rows.map((row) => row.querySelector("span span")!.textContent));
const marks = (selector: string) => search().locator(selector).locator("mark").allInnerTexts();
const tags = () => search().getByRole("group", { name: "Tags" }).getByRole("button");
const open = async () => {
  // The shortcut works once the page has rendered.
  await page.locator("main").waitFor();
  await press("ControlOrMeta+k");
  await search().waitFor();
};
const openOnPhone = async () => {
  await button().click();
  await dialog().getByRole("button", { name: "Search" }).tap();
  await search().waitFor();
};
const isClosed = () => search().waitFor({ state: "hidden" });
const found = () => page.evaluate(() => [...CSS.highlights.get("find")!].map(String));
/** Whether what is marked in the note is on screen. */
const isSeen = () =>
  page.evaluate(() => {
    const [first] = CSS.highlights.get("find")! as unknown as Iterable<Range>;
    const { top, bottom } = first.getBoundingClientRect();
    return top >= 60 && bottom <= innerHeight;
  });

const filler = paragraphs(60).join("\n\n");

test("words in any order and form find a note, and its row shows where", async () => {
  create(`Zebra farm\n\n${filler}\n\nTwo **striped** ones, evaluating quaggas.\n\n#quagga1`);
  create("Quagga, evaluated\n\nnothing more");
  await desktop();
  await page.goto(site);
  await open();
  await type("quaggas evaluation");
  await status("2 notes");
  // The words in the title come first, though that note is not the last changed.
  assert.deepEqual(await titles(), ["Quagga, evaluated", "Zebra farm"]);
  assert.deepEqual(await marks("[role=option]:nth-child(1)"), ["Quagga", "evaluated"]);
  await option(/^Zebra farm.*Two striped ones, evaluating quaggas\.$/).waitFor();
  assert.deepEqual(await marks("[role=option]:nth-child(2)"), ["evaluating", "quaggas"]);
});

test("a note opens at the passage, Find in note starts with it, and a step back returns to the results", async () => {
  for (let i = 0; i < 30; i++) create(`Gnu ${i}\n\n${filler}\n\nHere a gnu${i} grazes${i} alone, a wildebeest.\n\n${filler}`);
  await desktop();
  await page.goto(site);
  await open();
  await type("wildebeest alone");
  await status("30 notes");
  const list = search().locator(".scroll-list");
  await list.evaluate((element) => (element.scrollTop = 900));
  const row = search().getByRole("option").nth(15);
  const title = (await row.innerText()).split("\n")[0];
  // The pointer scrolls to the row first.
  await row.hover();
  const at = await list.evaluate((element) => element.scrollTop);
  assert.ok(at > 0);
  await row.click();
  await page.locator("article .note-text").waitFor();
  await isClosed();
  assert.deepEqual(await found(), ["alone", "wildebeest"]);
  assert.ok(await isSeen());

  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
  const bar = page.getByRole("search", { name: "Find in note" });
  assert.equal(await bar.getByRole("textbox").inputValue(), "wildebeest");
  assert.equal(await bar.getByRole("status").innerText(), "1 / 1");
  await press("Escape");
  assert.deepEqual(await found(), []);

  for (const step of [() => back("search").click(), () => page.goBack()]) {
    await step();
    await search().waitFor();
    assert.equal(await field().inputValue(), "wildebeest alone");
    await status("30 notes");
    assert.equal(await list.evaluate((element) => element.scrollTop), at);
    assert.equal((await search().getByRole("option", { selected: true }).innerText()).split("\n")[0], title);
    await focusIs("Search notes or tags");
    // The answer that comes again changes nothing.
    await page.waitForTimeout(400);
    assert.equal(await list.evaluate((element) => element.scrollTop), at);
    await press("Enter");
    await isClosed();
    await back("search").waitFor();
  }

  // Closed without a choice it is not kept, and the next one starts empty.
  await page.goBack();
  await search().waitFor();
  await press("Escape");
  await isClosed();
  await page.goForward();
  await page.locator("article .note-text").waitFor();
  assert.equal(await back("search").count(), 0);
  await open();
  assert.equal(await field().inputValue(), "");
  await search().getByRole("status").filter({ hasText: "Recent" }).waitFor();
});

test("a reload forgets the search, and the way back is to the list", async () => {
  create("Okapi\n\nin the forest");
  await desktop();
  await page.goto(site);
  await open();
  await type("okapi");
  await status("1 note");
  await press("Enter");
  await back("search").waitFor();
  await page.reload();
  await back("All notes").waitFor();
});

test("a search from a note finds a place in the same note, and what an edit leaves is not searched again", async () => {
  const id = create(`Tapir\n\n${filler}\n\nthe malayan one`);
  await desktop();
  await read(id);
  await open();
  await type("malayan");
  await status("1 note");
  await press("Enter");
  await page.waitForFunction(() => CSS.highlights.get("find")!.size === 1);
  assert.ok(await isSeen());

  await press("e");
  await text().waitFor();
  assert.deepEqual(await found(), []);
  await done();
  assert.deepEqual(await found(), []);
  await page.goBack();
  await search().waitFor();
  assert.equal(await field().inputValue(), "malayan");
});

test("an id, a link and an address find the note itself and those that lead there", async () => {
  const id = create(`Axolotl ${filler}`);
  create(`Pond\n\nwith [an animal](witt://notes/${id}) and [a page](https://axolotl.example/page)`);
  await desktop();
  for (const query of [id, `witt://notes/${id}`, `[Axolotl](witt://notes/${id})`, `${site}/notes/${id}`]) {
    await page.goto(site);
    await open();
    await field().fill(query);
    await status("2 notes");
    assert.equal((await titles())[1], "Pond", query);
    assert.deepEqual(await marks("[role=option]"), ["an animal"], query);
  }
  await press("Enter");
  await page.locator("article .note-text").waitFor();
  assert.ok(page.url().endsWith(id));
  assert.equal(await scrolled(), 0);

  await open();
  await field().fill("https://axolotl.example/page/");
  await status("1 note");
  assert.deepEqual(await marks("[role=option]"), ["a page"]);
});

test("the words in a row of a table and in code are found on the page", async () => {
  const id = create(`Lemurs\n\n${filler}\n\n| Name | Tail |\n| - | - |\n| indri | short |\n\n\`\`\`\nlet sifaka = 1\n\`\`\``);
  await desktop();
  for (const [query, words] of [["short indri", ["indri", "short"]], ["sifaka", ["sifaka"]]] as const) {
    await page.goto(site);
    await open();
    await type(query);
    await status("1 note");
    await press("Enter");
    await page.waitForURL(`${site}/notes/${id}`);
    await page.locator("article .note-text").waitFor();
    assert.deepEqual(await found(), words);
    assert.ok(await isSeen());
  }
});

test("tags stay in one row while typing, and nothing found offers to ask for less", async () => {
  create("Numbat one\n\n#numbat #marsupial");
  create("Numbat two\n\n#numbat");
  create("Kiwi\n\n#kiwibird");
  await desktop();
  await page.goto(site);
  await open();
  await type("numbat");
  await status("2 notes");
  assert.deepEqual(await tags().allInnerTexts(), ["numbat", "marsupial"]);
  await tags().filter({ hasText: "marsupial" }).click();
  await focusIs("Search notes or tags");
  await status("1 note");

  await field().fill("numbat two");
  await status("Nothing found");
  const again = search().getByRole("group", { name: "Search again" }).getByRole("button");
  assert.deepEqual(await again.allInnerTexts(), ["Without #marsupial", "Without numbat", "Without two"]);
  await again.first().click();
  await status("1 note");
  assert.deepEqual(await titles(), ["Numbat two"]);

  // The next search has no tag left from this one.
  await press("Escape");
  await isClosed();
  await open();
  assert.equal(await search().getByRole("button", { name: /^Remove the tag/ }).count(), 0);
});

test("a new query starts at the top, and a press before its answer opens nothing", async () => {
  for (let i = 0; i < 30; i++) create(`Heron ${i}\n\nheronry`);
  await desktop();
  await page.goto(site);
  await open();
  await type("heron");
  await status("30 notes");
  const list = search().locator(".scroll-list");
  await list.evaluate((element) => (element.scrollTop = 500));

  let answer = () => {};
  const held = new Promise<void>((resolve) => (answer = resolve));
  await page.route("**/api/notes?q=heronry*", async (route) => (await held, await route.continue()));
  await type("ry");
  assert.equal(await list.evaluate((element) => element.scrollTop), 0);
  await search().getByRole("option").first().click();
  await press("Enter");
  assert.ok(await search().isVisible());
  assert.equal(page.url(), `${site}/`);
  answer();
  await page.waitForResponse("**/api/notes?q=heronry*");
  await page.waitForTimeout(100);
  await press("Enter");
  await page.locator("article .note-text").waitFor();
});

test("on a phone the search key only closes the keyboard, and a step back does not open it", async () => {
  create(`Pangolin\n\n${filler}\n\nscales`);
  await phone();
  await page.goto(site);
  await heading("All notes").waitFor();
  await openOnPhone();
  assert.equal(await field().getAttribute("enterkeyhint"), "search");
  assert.equal(await field().getAttribute("autocorrect"), "off");
  assert.equal(await field().getAttribute("autocapitalize"), "off");
  await type("scales pangolin");
  await status("1 note");
  await press("Enter");
  assert.ok(await search().isVisible());
  assert.ok(!(await field().evaluate((element) => element === document.activeElement)));
  await option(/^Pangolin/).tap();
  await page.locator("article .note-text").waitFor();
  assert.ok(await isSeen());

  await back("search").tap();
  await status("1 note");
  assert.ok(!(await field().evaluate((element) => element === document.activeElement)));
});

test("on touch Enter opens the note that the arrows chose", async () => {
  create("Bongo one\n\nstripes");
  const id = create("Bongo two\n\nstripes");
  create("Bongo three\n\nstripes");
  await phone();
  await page.goto(site);
  await openOnPhone();
  await type("bongo");
  await status("3 notes");
  await press("ArrowDown");
  await press("Enter");
  await page.waitForURL(`${site}/notes/${id}`);
});

test("a short passage is found as whole words under the title", async () => {
  create(`Decision\n\nDecisions about sync\n\n${filler}\n\n## Decision`);
  await desktop();
  await page.goto(site);
  await open();
  await type("decision");
  await status("1 note");
  await press("Enter");
  await page.locator("article .note-text").waitFor();
  assert.equal(await page.evaluate(() => [...(CSS.highlights.get("find")! as unknown as Iterable<Range>)][0].startContainer.parentElement!.tagName), "H2");
  assert.ok(await isSeen());
});

/** A keyboard as that of iOS: it covers the page, which keeps its height, and can move it up by `moved`. */
const keyboard = (moved: number) =>
  page.evaluate((moved) => {
    const seen = window.visualViewport!;
    Object.defineProperties(seen, { height: { configurable: true, get: () => 500 }, offsetTop: { configurable: true, get: () => moved } });
    seen.dispatchEvent(new Event("resize"));
  }, moved);

test("with the keyboard of a phone the field and the end of the results stay in sight, in the search and for a link", async () => {
  for (let i = 0; i < 20; i++) create(`Ibex ${i}\n\nhorns`);
  const id = create("Goat\n\nword");
  await phone();

  const fits = async (dialog: ReturnType<typeof search>) => {
    // The sheet has slid in.
    await dialog.evaluate((element) => Promise.all(element.getAnimations().map((animation) => animation.finished)));
    await dialog.getByRole("option").nth(19).waitFor();
    for (const moved of [0, 340]) {
      await keyboard(moved);
      await dialog.locator(".scroll-list").evaluate((element) => (element.scrollTop = element.scrollHeight));
      const top = (await dialog.getByRole("combobox").boundingBox())!.y - moved;
      const last = (await dialog.getByRole("option").last().boundingBox())!;
      const end = last.y + last.height - moved;
      assert.ok(top >= 0 && top < 100, `moved by ${moved}, the field is at ${top}`);
      assert.ok(end <= 500, `moved by ${moved}, the results end at ${end}`);
    }
  };

  // A scroll to a row, or to the field, while the sheet is below the screen moves the page of iOS up.
  const watchMoves = () =>
    page.evaluate(() => {
      Element.prototype.scrollIntoView = () => document.body.setAttribute("data-moved", "");
      const focus = HTMLInputElement.prototype.focus;
      HTMLInputElement.prototype.focus = function (options) {
        if (!options?.preventScroll) document.body.setAttribute("data-moved", "");
        focus.call(this, options);
      };
    });
  const stayed = async () => assert.equal(await page.locator("body[data-moved]").count(), 0);

  await page.goto(site);
  await watchMoves();
  await openOnPhone();
  await focusIs("Search notes or tags");
  await stayed();
  await type("ibex");
  await status("20 notes");
  await fits(search());

  await edit(id);
  await watchMoves();
  await page.getByRole("button", { name: "More formatting" }).click();
  await page.getByRole("button", { name: "Link", exact: true }).click();
  await focusIs("Address or note");
  await stayed();
  await type("ibex");
  await fits(page.getByRole("dialog", { name: "Link" }));
});

test("the link dialog takes a link to a note as Copy link gives it", async () => {
  const target = create("Quokka\n\ntext");
  const id = create("Island\n\nword");
  await desktop();
  await edit(id);
  await page.getByRole("button", { name: "Link", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Link" });
  await dialog.getByRole("combobox").fill(`[Quokka](witt://notes/${target})`);
  await dialog.getByRole("option", { name: "Quokka" }).click();
  await done();
  await page.locator("article").getByRole("link", { name: "Quokka" }).waitFor();
  assert.match(cli(["read", id]), new RegExp(`witt://notes/${target}`));
});
