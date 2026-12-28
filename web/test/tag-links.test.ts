/** Checks in Chrome that a tag in a note leads to the list of its notes, as a person sees it. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { create, edit, onWord, page, press, read, site, text } from "./helpers.ts";
import { chip, focusIs, phone, scrolled, tag } from "./list-helpers.ts";
import { changed, open, paragraphs } from "./review-helpers.ts";

const links = () => page.locator("article").getByRole("link");
const chosen = (name: string) => page.waitForFunction((name) => location.pathname === "/" && document.querySelector("nav [aria-current=true]")?.textContent?.includes(name), name);

test("a press on a tag opens the list with that tag alone, and a step back returns to the place left", async () => {
  create("Another\n\n#wombat");
  const id = create(`Tagged\n\n${paragraphs(60).join("\n\n")}\n\n#other #Wombat`);
  await page.goto(site);
  create("Chosen before #before");
  await tag("before").click();
  await page.getByRole("link", { name: /Chosen before/ }).first().click();
  await page.waitForURL(/notes/);

  await read(id);
  const wombat = links().filter({ hasText: "#Wombat" });
  await wombat.scrollIntoViewIfNeeded();
  const at = await scrolled();
  assert.ok(at > 0);
  await wombat.click();
  await chosen("wombat");
  await focusIs("2 notes");
  assert.equal(await chip("Remove wombat").count(), 1);
  assert.equal(await chip(/^Remove/).count(), 1);
  assert.equal(await scrolled(), 0);

  await page.goBack();
  await page.waitForURL(`${site}/notes/${id}`);
  await page.waitForFunction((at) => Math.abs(window.scrollY - at) < 2, at);
});

test("a tag is reached and pressed with the keyboard", async () => {
  await read(create("Keys\n\n#keyed"));
  await links().focus();
  await press("Enter");
  await chosen("keyed");
});

test("a tag in capitals leads to its notes in any alphabet", async () => {
  for (const [written, name] of [["#ИДЕЯ", "идея"], ["#ΟΔΟΣ", "οδοσ"], ["#İzmir", "izmir"]]) {
    await read(create(`Capitals\n\n${written}`));
    await links().click();
    await focusIs("1 note");
    assert.equal(await chip(`Remove ${name}`).count(), 1);
  }
});

test("a tap on a tag opens its list, and two taps beside it still edit", async () => {
  await phone();
  const id = create("Tapped words\n\n#tapped");
  await read(id);
  const { x, y } = await onWord("words");
  await page.touchscreen.tap(x, y);
  await page.touchscreen.tap(x, y);
  await text().waitFor();
  assert.equal(await links().count(), 0);

  await read(id);
  await links().tap();
  await page.waitForURL(`${site}/?tags=tapped`);
  await chip("Remove tapped").waitFor();
});

test("selecting the letters of a tag does not leave the note", async () => {
  await read(create("Selected\n\n#selecting"));
  const from = await onWord("#selecting", false, 1);
  const to = await onWord("#selecting", false, 7);
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(to.x, to.y, { steps: 5 });
  await page.mouse.up();
  assert.match(await page.evaluate(() => String(getSelection())), /elect/);
  assert.match(page.url(), /notes/);
});

test("only a tag of the note as it is now leads to a list", async () => {
  const id = create("Kinds\n\n(#yes) #a#b #12 `#code` [#link](https://example.com) **#bold** $#math$\n\n```\n#block\n```");
  await read(id);
  assert.deepEqual(await links().allInnerTexts(), ["#yes", "#a", "#link", "#bold"]);
  // What only looks like a tag has no color either.
  const colored = await page.evaluate(() => [...(CSS.highlights.get("tag") as unknown as Set<Range>)].map(String));
  assert.ok(colored.includes("#a"));
  assert.ok(!colored.includes("#b"));

  await edit(id);
  assert.equal(await page.locator(".tag-link").count(), 0);
  await page.goto(`${site}/notes/${id}/revisions/1`);
  await page.locator("article .note-text").waitFor();
  assert.equal(await page.locator(".tag-link").count(), 0);
});

test("in a review the tags of the old text lead nowhere", async () => {
  await changed("Review\n\nstays\n\nGone for good #gone", "Review\n\nstays\n\n- Something quite new #came");
  await open();
  assert.deepEqual(await links().allInnerTexts(), ["#came"]);
});
