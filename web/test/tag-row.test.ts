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

test("a chip that a poll takes away gives the focus to the heading", async () => {
  const [both] = fill([[1, "limit beyond"]]);
  fill([[10, "limit beyond"]]);
  await desktop();
  await page.goto(site);
  await tag("limit").click();
  await chip(/^Narrow to limit and beyond,/).focus();

  cli(["write", both], "Now without tags");
  await heading("10 notes").waitFor();
  assert.deepEqual(await offered(), ["limit"]);
  assert.equal(await focused(), "10 notes");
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
