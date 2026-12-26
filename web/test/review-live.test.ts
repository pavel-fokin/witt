/** Checks in Chrome the changes of agents that come while a note is open, or in review, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { create, page, read, site } from "./helpers.ts";
import { back } from "./list-helpers.ts";
import { agent, changed, close, count, counter, current, noAnchoring, open, panel, paragraphs, places, poll, position, reason, unread } from "./review-helpers.ts";

test("a change that comes during a review joins it, the current place stays, and it is viewed", async () => {
  const id = await changed("Note\n\none\n\ntwo\n\nthree\n\nfour", ["Note\n\none\n\ntwo!\n\nthree\n\nfour", "two"], ["Note\n\none\n\ntwo!\n\nthree!\n\nfour", "three"]);
  await open();
  assert.equal(await reason(), "three");

  agent(id, "Note\n\none!\n\ntwo!\n\nthree!\n\nfour", "one");
  await poll();
  await page.waitForFunction(() => document.querySelectorAll("article ins").length === 3);
  assert.equal(await position(), "3 of 3, changed");
  assert.equal(await reason(), "three");
  assert.equal(await page.locator("article ins[data-current]").evaluate((element) => element.closest("p")!.textContent), "three!");

  await close();
  assert.equal(await unread(), false);
  await read(id);
  assert.equal(await count(), "3 changes");
  assert.equal(await unread(), false);
});

test("changes that come while the note is open are added to the count", async () => {
  const id = create("Note\n\none\n\ntwo");
  await read(id);
  await page.waitForLoadState("networkidle");
  agent(id, "Note\n\none!\n\ntwo");
  await poll();
  await counter().waitFor();
  agent(id, "Note\n\none!\n\ntwo!");
  await poll();
  await page.getByRole("button", { name: /^2 changes/ }).waitFor();
  assert.ok(await unread());
});

/** Says that the person has read the note, as the page does after some seconds. What came before the first read has no dot. */
const recordRead = async (id: string, revision = 1) =>
  assert.equal((await page.request.post(`${site}/api/notes/${id}/reads`, { data: { revision } })).status(), 204);

test("the dot of a note goes out when it is opened, and its changes stay new", async () => {
  const id = create("Dotted\n\nbody");
  await recordRead(id);
  await read(id);
  await page.goto(site);

  const row = page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"]`);
  const dot = row.locator('[title="New changes"]');
  await row.waitFor();
  assert.equal(await dot.count(), 0);
  agent(id, "Dotted\n\nbody changed");
  // The page asks for the notes every few seconds.
  await dot.waitFor({ timeout: 12_000 });

  await row.click();
  await page.locator("article .note-text").waitFor();
  await counter().waitFor();
  assert.ok(await unread());
  await back().click();
  await row.waitFor();
  assert.equal(await dot.count(), 0);
});

test("a change of a note never opened here gives it a dot and a count", async () => {
  const id = create("Unopened\n\nbody");
  agent(id, "Unopened\n\nbody before the list");
  // On another device.
  await recordRead(id, 2);
  const row = page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"]`);
  const dot = row.locator('[title="New changes"]');
  await page.goto(site);
  await row.waitFor();
  await page.waitForLoadState("networkidle");
  assert.equal(await dot.count(), 0);

  agent(id, "Unopened\n\nbody after the list");
  await dot.waitFor({ timeout: 12_000 });
  // It is not forgotten with the page.
  await page.goto(site);
  await dot.waitFor();

  await row.click();
  await counter().waitFor();
  assert.equal(await count(), "1 change");
  await open();
  assert.deepEqual(await places(), [{ old: "before", now: "after" }]);
});

test("a new note of an agent has a dot until it is read on any device", async () => {
  await recordRead(create("Read first"));
  const id = create("Made by an agent");
  const dot = page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"] [title="New changes"]`);
  await page.goto(site);
  await dot.waitFor();

  await recordRead(id);
  await dot.waitFor({ state: "detached", timeout: 12_000 });
});

test("a change of the note on screen gives a new count and no dot", async () => {
  const id = create("On screen\n\nbody");
  await recordRead(id);
  await read(id);
  agent(id, "On screen\n\nbody changed");
  await counter().waitFor({ timeout: 12_000 });
  assert.ok(await unread());
  await page.waitForTimeout(500);
  await back().click();
  const row = page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"]`);
  await row.waitFor();
  assert.equal(await row.locator('[title="New changes"]').count(), 0);
});

for (const anchoring of [true, false]) {
  test(`a change that comes above the line being read during a review does not move it${anchoring ? "" : ", without scroll anchoring"}`, async () => {
    const lines = paragraphs(80);
    const first = lines.join("\n\n").replace("line 40", "row 40");
    const id = await changed(lines.join("\n\n"), first);
    if (!anchoring) await noAnchoring();
    await open();
    await page.waitForTimeout(800);
    await page.evaluate(() => scrollTo(0, 900));
    const top = async () => Math.round((await page.getByText("line 30", { exact: true }).boundingBox())!.y);
    const before = await top();

    agent(id, first.replace("line 0", "a new start\n\nand more of it\n\nline 0").replace("line 2\n", "row 2\n"));
    await poll();
    await page.getByRole("button", { name: /^3 changes/ }).waitFor();
    assert.equal(await top(), before);
  });
}

test("a review opened while a newer change loads keeps what it shows", async () => {
  const id = await changed("Note\n\none\n\ntwo\n\nthree", "Note\n\none!\n\ntwo\n\nthree");
  await open();
  await close();
  agent(id, "Note\n\none!\n\ntwo!\n\nthree");
  await read(id);
  await page.waitForLoadState("networkidle");
  await open();
  await close();
  agent(id, "Note\n\none!\n\ntwo!\n\nthree!");

  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/notes/*/revisions/*", async (route) => {
    await held;
    await route.continue();
  });
  const asked = page.waitForRequest("**/api/notes/*/revisions/*");
  await poll();
  await asked;
  await open();
  assert.match(await current(), /two!three$/);
  release();
  await page.waitForFunction(() => document.querySelectorAll("article ins").length === 2);
  assert.equal(await position(), "1 of 2, changed");
  assert.match(await current(), /one!two!three!/);
});

test("a load that fails during a review leaves it, and is tried again", async () => {
  const id = await changed("Note\n\none\n\ntwo", "Note\n\none!\n\ntwo");
  await open();
  await page.route("**/api/notes/*/revisions", (route) => route.abort());
  const failed = page.waitForEvent("requestfailed", (request) => request.url().endsWith("/revisions"));
  agent(id, "Note\n\none!\n\ntwo!");
  await poll();
  await failed;
  await page.waitForTimeout(300);
  assert.equal(await panel().count(), 1);
  assert.deepEqual(await places(), [{ old: "", now: "!" }]);

  await page.unroute("**/api/notes/*/revisions");
  await page.waitForFunction(() => document.querySelectorAll("article ins").length === 2, undefined, { timeout: 12_000 });
});
