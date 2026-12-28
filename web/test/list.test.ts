/** Checks in Chrome the list of notes, its narrowing by tags, and the way into a note and back, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, edit, openPage, page, press, read, site, type } from "./helpers.ts";
import { back, boxOf, button, chip, chips, desktop, fill, focused, focusIs, heading, moreTags, offered, phone, places, scrolled, settled, shortcut, tag } from "./list-helpers.ts";

const list = () => page.getByRole("navigation", { name: "Notes" });

test("the row narrows the list and keeps its order until the first tag goes", async () => {
  fill([
    [6, "main big"],
    [4, "main mid"],
    [1, "main small"],
    [3, "big mid"],
    [2, "big other"],
  ]);
  await desktop();
  await page.goto(site);
  await tag("main").click();
  await heading("11 notes").waitFor();
  assert.deepEqual(await offered(), ["main", "big", "mid", "small"]);

  await chips().getByRole("button", { name: "Narrow to main and big, 6 notes" }).click();
  await heading("6 notes").waitFor();
  assert.deepEqual(await offered(), ["main", "big", "mid", "small"]);
  assert.ok(await chips().getByRole("button", { name: "Narrow to main and big and mid, 0 notes" }).isDisabled());

  // The first tag goes, so the order is made from the next chosen one.
  await chips().getByRole("button", { name: "Remove main" }).click();
  await heading("11 notes").waitFor();
  assert.deepEqual(await offered(), ["big", "main", "mid", "other"]);
  assert.equal(await focused(), "11 notes");

  await chips().getByRole("button", { name: "Remove big" }).click();
  await heading("All notes").waitFor();
  assert.equal(await chips().count(), 0);
  assert.equal(await focused(), "All notes");
});

test("a tag of one note offers its other tags, and one that lost its notes can still be removed", async () => {
  const [id] = fill([[1, "single side"]]);
  await desktop();
  await page.goto(site);
  await tag("single").click();
  assert.deepEqual(await offered(), ["single", "side"]);
  await chip("Narrow to single and side, 1 note").click();
  await chip("Remove side").click();

  cli(["write", id], "No tag now");
  await heading("0 notes").waitFor();
  await page.getByText("No notes match").waitFor();
  assert.deepEqual(await offered(), ["single", "side"]);
  await chips().getByRole("button", { name: "Remove single" }).click();
  await heading("All notes").waitFor();
});

test("on a phone the list is at its place after a visit to a note", async () => {
  fill([[30, "place"]]);
  await phone();
  await page.goto(site);
  const last = page.getByRole("link", { name: "place 3", exact: true });
  await last.scrollIntoViewIfNeeded();
  const before = await page.evaluate(() => window.scrollY);
  assert.ok(before > 0);

  await last.click();
  await page.locator("article .note-text").waitFor();
  await page.goBack();
  await heading("All notes").waitFor();
  await page.waitForFunction((y) => window.scrollY === y, before);
});

test("the page is never wider than the window, and many tags do not stretch it", async () => {
  const long = "a-very-long-tag-that-has-no-place-to-break-anywhere-in-it";
  const id = create(`${"Longwordwithoutanyspaces".repeat(8)}\n\n#${long} ${Array.from({ length: 60 }, (_, i) => `#many${i}`).join(" ")}`);
  fill([[11, long]]);

  for (const width of [320, 390, 768, 1100]) {
    await openPage({ viewport: { width, height: 760 }, hasTouch: width < 1000, isMobile: width < 1000 });
    if (width < 768) await page.goto(site);
    else await read(id);
    const wider = () => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    await (width < 768 ? heading("All notes") : page.locator("article .note-text")).waitFor();
    assert.equal(await wider(), 0, `${width}`);

    if (width < 768) await button().click();
    await moreTags().click();
    await tag("many0").waitFor();
    const scrolls = await places().evaluate((nav) => nav.scrollHeight > nav.clientHeight);
    assert.ok(scrolls, "the tags fit in the panel, so this checks nothing");
    assert.equal(await wider(), 0, `${width}`);
    // Recently deleted stays in sight under the tags.
    assert.ok(await page.getByRole("link", { name: "Recently deleted" }).evaluate((link) => link.getBoundingClientRect().bottom <= innerHeight));

    await tag(long).click();
    await chips().waitFor();
    assert.equal(await wider(), 0, `${width}`);
    await chips().getByRole("button", { name: `Remove ${long}` }).click();
  }
});

test("a focused row is not covered by Not synced", async () => {
  fill([[20, "covered"]]);
  for (const chosen of [false, true]) {
    await openPage({ viewport: { width: 400, height: 500 } });
    await page.goto(site);
    await page.evaluate(() => (document.documentElement.dataset.unsynced = ""));
    if (chosen) {
      await button().click();
      await tag("covered").click();
    }
    const links = page.getByRole("navigation", { name: "Notes" }).getByRole("link");
    await links.nth(15).focus();
    await page.evaluate(() => window.scrollBy(0, 200));
    for (let i = 0; i < 10; i++) {
      await press("Shift+Tab");
      const hidden = await page.evaluate(() => {
        const { x, y } = document.activeElement!.getBoundingClientRect();
        return !document.activeElement!.contains(document.elementFromPoint(x + 5, y + 2));
      });
      assert.ok(!hidden, `chosen: ${chosen}, step ${i}`);
    }
  }
});

test("a title takes at most two lines", async () => {
  create(`Two lines ${"of a long title ".repeat(30)}`);
  for (const open of [phone, desktop]) {
    await open();
    await page.goto(site);
    const lines = await page
      .getByRole("navigation", { name: "Notes" })
      .getByText(/^Two lines/)
      .evaluate((title) => Math.round(title.getBoundingClientRect().height / parseFloat(getComputedStyle(title).lineHeight)));
    assert.equal(lines, 2);
  }
});

test("on a phone a note has the way back to the notes", async () => {
  const id = create("Way back\n\ntext");
  await phone();
  await read(id);
  await back().click();
  await heading("All notes").waitFor();
});

test("from md up the address of the list shows it, and a note opens in its place", async () => {
  const id = create("Opened in place\n\ntext");
  await desktop();
  await page.goto(site);
  await heading("All notes").waitFor();
  await list().getByRole("link", { name: "Opened in place" }).click();
  await page.locator("article .note-text").waitFor();
  assert.equal(page.url(), `${site}/notes/${id}`);
  assert.equal(await list().count(), 0);

  await back().click();
  await list().waitFor();
  assert.equal(page.url(), `${site}/`);
});

test("from md up the way back returns to the same place and the same tags", async () => {
  fill([[40, "returned"]]);
  await desktop();
  await page.goto(site);
  await tag("returned").click();
  await heading("40 notes").waitFor();
  const last = list().getByRole("link", { name: "returned 3", exact: true });
  await last.scrollIntoViewIfNeeded();
  const before = await scrolled();
  assert.ok(before > 0);

  await last.click();
  await page.locator("article .note-text").waitFor();
  await back("Notes").click();
  await chip("Remove returned").waitFor();
  await page.waitForFunction((y) => window.scrollY === y, before);
});

test("a tag chosen in a note opens the list at its top, and the list keeps its new place", async () => {
  fill([[30, "chosen"]]);
  fill([[30, "deeper"]]);
  await desktop();
  await page.goto(site);
  const deep = list().getByRole("link", { name: "chosen 2", exact: true });
  await deep.scrollIntoViewIfNeeded();
  const old = await scrolled();
  await deep.click();
  await page.locator("article .note-text").waitFor();

  // The place of the list in every frame from its first one.
  await page.evaluate(() => {
    const places: number[] = [];
    Object.assign(window, { listPlaces: places });
    const look = () => {
      if (location.pathname === "/") places.push(window.scrollY);
      requestAnimationFrame(look);
    };
    requestAnimationFrame(look);
  });
  await tag("chosen").click();
  await heading("30 notes").waitFor();
  await focusIs("30 notes");
  await page.waitForFunction(() => (window as unknown as { listPlaces: number[] }).listPlaces.length > 5);
  assert.deepEqual(await page.evaluate(() => [...new Set((window as unknown as { listPlaces: number[] }).listPlaces)]), [0]);

  const next = list().getByRole("link", { name: "chosen 12", exact: true });
  await next.scrollIntoViewIfNeeded();
  const before = await scrolled();
  assert.notEqual(before, old);
  await next.click();
  await page.locator("article .note-text").waitFor();
  await back("Notes").click();
  await chip("Remove chosen").waitFor();
  await page.waitForFunction((y) => window.scrollY === y, before);

  // A step back to the entry that the choice made does not make it again.
  await list().getByRole("link", { name: "chosen 29", exact: true }).click();
  await page.locator("article .note-text").waitFor();
  await tag("deeper").click();
  await chip("Remove deeper").click();
  await heading("All notes").waitFor();
  await list().getByRole("link", { name: "deeper 29", exact: true }).click();
  await page.locator("article .note-text").waitFor();
  await page.goBack();
  await heading("All notes").waitFor();
  assert.equal(await chips().count(), 0);
});

test("a tag chosen during an edit saves it first", async () => {
  fill([[1, "saving"]]);
  const id = create("Kept first\n\nbefore");
  await desktop();
  await edit(id);
  await type(" and after");
  await moreTags().click();
  await tag("saving").click();
  await chip("Remove saving").waitFor();
  assert.match(contentOf(id), /before and after/);
});

test("a tag chosen during an edit that cannot be saved changes nothing", async () => {
  fill([[1, "refused"]]);
  const id = create("Refused\n\ntext");
  await desktop();
  await edit(id);
  await press("ControlOrMeta+a");
  await press("Backspace");
  await moreTags().click();
  await tag("refused").click();

  await page.getByRole("alert").filter({ hasText: "This note is empty. Delete it?" }).waitFor();
  assert.equal(page.url(), `${site}/notes/${id}`);
  assert.equal(await tag("All notes").getAttribute("aria-current"), "true");
  assert.equal(await tag("refused").getAttribute("aria-current"), null);
  await back().click();
  await heading("All notes").waitFor();
  assert.equal(await chips().count(), 0);
});

test("from md up the text of the list starts where the text of a note does", async () => {
  create("Aligned text\n\nbody");
  for (const width of [800, 1280]) {
    await desktop(width);
    for (const state of ["visible", "hidden"] as const) {
      await page.goto(site);
      await places().waitFor({ state });
      await settled();
      const row = list().getByText("Aligned text", { exact: true }).first();
      const inList = (await boxOf(row)).x;
      await row.click();
      await page.locator("article .note-text").waitFor();
      assert.equal((await boxOf(page.locator("article .note-text > *").first())).x, inList, `${width}, ${state}`);
      await shortcut();
    }
  }
});

test("the list is cut by day for a week, then into 30 days and months", async () => {
  await page.clock.setFixedTime(new Date(2026, 11, 26, 12));
  const days: [title: string, date: Date][] = [
    ["today", new Date(2026, 11, 26, 0, 1)],
    ["yesterday", new Date(2026, 11, 25, 23, 59)],
    ["two days ago", new Date(2026, 11, 24)],
    ["six days ago", new Date(2026, 11, 20)],
    ["a week ago", new Date(2026, 11, 19, 23)],
    ["30 days ago", new Date(2026, 10, 26)],
    ["31 days ago", new Date(2026, 10, 25, 23)],
    ["last year", new Date(2025, 10, 30)],
  ];
  const notes = days.map(([title, date], i) => ({ id: `aaaaa${i}`, title, tags: [], revision: 1, hash: "", updatedAt: date.toISOString(), archived: false }));
  await page.route("**/api/notes?*", (route) => route.fulfill({ json: route.request().url().includes("archived") ? [] : notes }));
  await page.goto(site);
  await heading("Today").waitFor();

  const groups = await page.locator("nav[aria-label=Notes] section").evaluateAll((sections) =>
    sections.map((section) => [section.querySelector("h2")!.textContent, ...[...section.querySelectorAll("a")].map((a) => a.textContent)]),
  );
  assert.deepEqual(groups, [
    ["Today", "today"],
    ["Yesterday", "yesterday"],
    ["Thursday", "two days ago"],
    ["Sunday", "six days ago"],
    ["Previous 30 days", "a week ago", "30 days ago"],
    ["November", "31 days ago"],
    ["November 2025", "last year"],
  ]);
});

test("on touch the titles of the list are equally far from each other, on one line or two", async () => {
  const long = "a title that is long enough for two lines of a phone and more";
  for (const title of ["Even one", `Even ${long}`, `Even too ${long}`, "Even two", "Even three"]) create(`${title}\n\n#even`);
  await phone();
  await page.goto(site);
  const titles = page.locator('nav[aria-label=Notes] a[title^="Even"] > span:first-child');
  await titles.first().waitFor();
  const boxes = await titles.evaluateAll((spans) => spans.map((span) => span.getBoundingClientRect()).map(({ top, bottom }) => [top, bottom]));
  assert.deepEqual(boxes.map(([top, bottom]) => bottom - top), [24, 24, 48, 48, 24]);
  assert.deepEqual(boxes.slice(1).map(([top], i) => top - boxes[i][1]), [20, 20, 20, 20]);
});
