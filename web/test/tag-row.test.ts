/** Checks in Chrome the row of tags over the list of notes, as a person sees it. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, create, page, press, site } from "./helpers.ts";
import { button, chip, chips, desktop, fill, focused, heading, offered, phone, tag } from "./list-helpers.ts";

/** Where each chip is in its row, and how wide, whatever the row is scrolled to. */
const placed = () =>
  chips().evaluate((row) =>
    [...row.children].map((chip) => {
      const { x, width } = chip.getBoundingClientRect();
      return `${chip.firstElementChild!.textContent} ${Math.round(x + row.scrollLeft)} ${Math.round(width)}`;
    }),
  );

test("no chip moves when a tag is added or removed", async () => {
  fill([
    [11, "still wide"],
    [2, "still narrow"],
    [1, "still wide other"],
  ]);
  for (const open of [phone, desktop]) {
    await open();
    await page.goto(site);
    if (open === phone) await button().click();
    await tag("still").click();
    const before = await placed();

    for (const name of [/^Narrow to still and wide,/, /^Narrow to still and wide and other,/, /^Remove wide/, /^Remove other/]) {
      await chip(name).click();
      assert.deepEqual(await placed(), before, `${name}`);
    }
  }
});

test("a chip that fades under the poll keeps the focus, and a press on it does nothing", async () => {
  const [both] = fill([[1, "fade gone"]]);
  fill([[11, "fade"]]);
  await desktop();
  await page.goto(site);
  await tag("fade").click();
  await chip(/^Narrow to fade and gone,/).focus();

  cli(["write", both], "Now without tags");
  await chip("Narrow to fade and gone, 0 notes").and(page.locator("[aria-disabled=true]")).waitFor();
  assert.equal(await focused(), "Narrow to fade and gone, 0 notes");
  await press("Enter");
  await heading("11 notes").waitFor();
  assert.equal(await chip(/^Remove/).count(), 1);
});

test("no chip moves when a poll takes a number to two digits", async () => {
  fill([[9, "digits nine last"], [3, "digits"]]);
  await desktop();
  await page.goto(site);
  await tag("digits").click();
  await chip("Narrow to digits and nine, 9 notes").waitFor();
  const before = await placed();

  fill([[1, "digits nine last"]]);
  await chip("Narrow to digits and nine, 10 notes").waitFor();
  assert.deepEqual(await placed(), before);
});

test("a tag that comes to share notes after the choice is added at the end of the row", async () => {
  fill([[11, "late early"]]);
  await desktop();
  await page.goto(site);
  await tag("late").click();
  const before = await placed();

  create("Later\n\n#late #newer");
  await chip(/^Narrow to late and newer,/).waitFor();
  assert.deepEqual((await placed()).slice(0, -1), before);
  assert.deepEqual(await offered(), ["late", "early", "newer"]);
});

test("the row starts at its start after a choice, and shows the last chosen tag after a visit to a note", async () => {
  const many = Array.from({ length: 12 }, (_, i) => `side${i + 10}`).join(" ");
  fill([[11, `aside ${many}`]]);
  await phone();
  await page.goto(site);
  await button().click();
  await tag("aside").click();
  await chip(/and side21,/).click();

  const inSight = () =>
    chip("Remove side21").evaluate((chip) => {
      const { left, right } = chip.getBoundingClientRect();
      return left >= 0 && right <= innerWidth;
    });
  await page.getByRole("link", { name: /^aside / }).first().click();
  await page.locator("article .note-text").waitFor();
  await page.goBack();
  await chip("Remove side21").waitFor();
  assert.ok(await inSight());

  await button().click();
  await tag("aside").click();
  await chip("Remove aside").waitFor();
  assert.equal(await chips().evaluate((row) => row.scrollLeft), 0);
});

/** The number that is seen by the heading. */
const seenCount = () => page.locator("header h1 + span[aria-hidden]").textContent();

test("All notes says how many there are and offers all tags, the most used first", async () => {
  fill([[3, "common rare"], [20, "common"], [1, "alone"]]);
  create("Without a tag");
  await desktop();
  await page.goto(site);
  await chips().waitFor();

  const total = await page.getByRole("navigation", { name: "Notes" }).getByRole("link").count();
  assert.equal(await seenCount(), String(total));
  const tags = await offered();
  assert.deepEqual(tags.filter((name) => ["common", "rare", "alone"].includes(name!)), ["common", "rare", "alone"]);
  assert.ok(!tags.includes("Untagged"));
  await chip("Narrow to common, 23 notes").waitFor();
});

test("a chip of All notes opens the list of its tag, with a step back", async () => {
  fill([[13, "opened beside"], [12, "opened"]]);
  await phone();
  await page.goto(site);
  await chip("Narrow to opened, 25 notes").click();
  await heading("25 notes").waitFor();
  assert.equal(await focused(), "25 notes");
  assert.equal(page.url(), `${site}/?tags=opened`);
  assert.deepEqual(await offered(), ["opened", "beside"]);

  await page.goBack();
  await heading("All notes").waitFor();
  assert.equal(await chip(/^Remove/).count(), 0);
});

test("the row of All notes starts at its start when the last chosen tag goes", async () => {
  const many = Array.from({ length: 12 }, (_, i) => `edge${i + 10}`).join(" ");
  // The most used tag, so that it is first both alone and among all.
  fill([[60, `most ${many}`]]);
  await phone();
  await page.goto(`${site}/?tags=most`);
  await chip("Remove most").waitFor();
  await chips().evaluate((row) => (row.scrollLeft = 20));
  await chip("Remove most").click();
  await heading("All notes").waitFor();
  assert.equal(await focused(), "All notes");
  assert.equal(await chips().evaluate((row) => row.scrollLeft), 0);
});

test("the row of All notes keeps its chips in place while the person is there, and is put in order when they come back", async () => {
  const [id] = fill([[1, "leaving"]]);
  await desktop();
  await page.goto(site);
  await chip("Narrow to leaving, 1 note").focus();
  const before = await offered();

  cli(["write", id], "Now without tags");
  fill([[90, "newest"]]);
  await chip("Narrow to newest, 90 notes").waitFor();
  assert.equal(await focused(), "Narrow to leaving, 0 notes");
  assert.deepEqual(await offered(), [...before, "newest"]);

  await page.getByRole("link", { name: "newest 0", exact: true }).click();
  await page.locator("article .note-text").waitFor();
  await page.goBack();
  await heading("All notes").waitFor();
  const after = await offered();
  assert.equal(after[0], "newest");
  assert.ok(!after.includes("leaving"));
});
