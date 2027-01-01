/** Checks in Chrome which changes of agents the counter of a note counts and calls new, as a person sees them, also when something goes wrong. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, onWord, ownKey, page, press, read, text, type } from "./helpers.ts";
import { agent, changed, close, count, counter, current, open, panel, places, poll, reason, unread } from "./review-helpers.ts";

test("a note first opened here has no changes, and later ones are counted and new, also after a reload", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph");
  await read(id);
  assert.equal(await count(), "");

  agent(id, "Note\n\nfirst paragraph\n\nsecond paragraph");
  await read(id);
  assert.equal(await count(), "1 change");
  assert.ok(await unread());
  assert.equal(await counter().getAttribute("aria-expanded"), "false");
  // The note reads clean.
  assert.equal(await page.locator("article :is(ins, del, [data-place])").count(), 0);
  assert.equal(await panel().count(), 0);

  await read(id);
  assert.equal(await count(), "1 change");
  assert.ok(await unread());

  agent(id, "Note\n\nfirst paragraph\n\nsecond paragraph\n\nthird");
  await read(id);
  assert.equal(await count(), "2 changes");
  assert.ok(await unread());
});

test("changes are viewed by the review, stay to be opened again, and a later one starts the count anew", async () => {
  const id = await changed("Note\n\none\n\ntwo\n\nthree", ["Note\n\none!\n\ntwo\n\nthree", "first"]);
  await open();
  assert.equal(await counter().getAttribute("aria-expanded"), "true");
  await close();
  assert.equal(await count(), "1 change");
  assert.equal(await unread(), false);

  await read(id);
  assert.equal(await count(), "1 change");
  assert.equal(await unread(), false);
  await open();
  assert.deepEqual(await places(), [{ old: "", now: "!" }]);
  await close();

  agent(id, "Note\n\none!\n\ntwo!\n\nthree", "second");
  await read(id);
  assert.equal(await count(), "1 change");
  assert.ok(await unread());
  await open();
  assert.equal(await reason(), "second");
  assert.match(await current(), /one!two!/);

  // Not viewed, more is added to it.
  await close();
  agent(id, "Note\n\none!\n\ntwo!\n\nthree!");
  await read(id);
  assert.equal(await count(), "1 change");
  agent(id, "Note\n\none!\n\ntwo!\n\nthree!\n\nfour");
  await read(id);
  assert.equal(await count(), "2 changes");
});

test("a note that the browser has seen starts at the revision seen last", async () => {
  const id = create("Note\n\none\n\ntwo");
  agent(id, "Note\n\none!\n\ntwo");
  agent(id, "Note\n\none!\n\ntwo!");
  await page.addInitScript(([id, reviewed, seen]) => localStorage.getItem(reviewed) ?? localStorage.setItem(seen, JSON.stringify({ [id]: 2 })), [id, ownKey("reviewed"), ownKey("seen")]);
  await read(id);
  assert.equal(await count(), "1 change");
  await open();
  assert.match(await current(), /two!/);
  assert.equal((await places()).length, 1);
});

test("the person's own edit is not a change, and an agent's after it has the person's text as the old one", async () => {
  const id = await changed("Note\n\nalpha beta gamma\n\nkeep", "Note\n\nalpha agent gamma\n\nkeep!");
  await press("e");
  await text().waitFor();
  assert.equal(await counter().count(), 0);
  await page.locator("[contenteditable] p").nth(1).click();
  await press("End");
  await type(" mine");
  await done();
  assert.equal(await count(), "1 change");
  await open();
  assert.deepEqual(await places(), [{ old: "", now: "!" }]);

  agent(id, contentOf(id).replace("mine", "theirs"));
  await read(id);
  await open();
  assert.deepEqual(await places(), [{ old: "mine", now: "theirs" }]);
});

test("the person's edit of a place takes it out of the count, also after it was viewed", async () => {
  await changed("Note\n\nfirst\n\nsecond", "Note\n\nfirst!\n\nsecond!");
  await open();
  await close();
  await press("e");
  await text().waitFor();
  await press(process.platform === "darwin" ? "Meta+ArrowDown" : "Control+End");
  await type(" and more");
  await done();
  assert.equal(await count(), "1 change");
  assert.equal(await unread(), false);
});

test("the person's edit of a list leaves the changes of its other items", async () => {
  const id = await changed("List\n\n-   one\n    -   nested\n-   two\n-   three", "List\n\n-   one!\n    -   nested\n-   two\n-   three");
  const { x, y } = await onWord("three");
  await page.mouse.dblclick(x, y);
  await text().waitFor();
  await type("X");
  await done();
  // The editor wrote the whole list its own way.
  assert.match(contentOf(id), /^- one!/m);
  assert.equal(await count(), "1 change");
});

test("a note shows without changes if its history cannot be loaded, and gets them on a later poll", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  await read(id);
  await page.waitForLoadState("networkidle");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph");
  await page.route("**/api/notes/*/revisions", (route) => route.abort());
  await read(id);
  assert.equal(await count(), "");
  assert.match(await page.locator("article").innerText(), /second paragraph/);

  await page.unroute("**/api/notes/*/revisions");
  await counter().waitFor({ timeout: 12_000 });
  assert.ok(await unread());
});

test("a change whose text could not be loaded is still new on the next reading", async () => {
  const id = create("Note\n\none\n\ntwo");
  await read(id);
  await page.waitForLoadState("networkidle");
  agent(id, "Note\n\none\n\ntwo!");
  await page.route("**/api/notes/*/revisions/*", (route) => route.abort());
  await read(id);
  assert.equal(await count(), "");
  await page.unroute("**/api/notes/*/revisions/*");

  await read(id);
  assert.equal(await count(), "1 change");
  assert.ok(await unread());
});

test("a revision of an unknown author is not a change", async () => {
  const id = create("Note\n\none");
  await read(id);
  agent(id, "Note\n\ntwo");
  await page.route("**/api/notes/*/revisions", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: (await response.json()).map((revision: object) => ({ ...revision, source: "" })) });
  });
  await read(id);
  assert.equal(await count(), "");
});

for (const [name, script] of [
  ["blocked", () => Object.defineProperty(window, "localStorage", { get: () => { throw new DOMException("blocked"); } })],
  ["broken", (keys: string[]) => keys.forEach((key) => localStorage.setItem(key, "null"))],
] as const) {
  test(`${name} storage does not break the page, and the changes are counted and viewed`, async () => {
    await page.addInitScript(script, [ownKey("seen"), ownKey("reviewed")]);
    const id = create("Note\n\none");
    await read(id);
    await page.waitForLoadState("networkidle");
    assert.equal(await count(), "");
    agent(id, "Note\n\ntwo");
    await poll();
    await counter().waitFor({ timeout: 12_000 });
    assert.equal(await count(), "1 change");
    assert.ok(await unread());
    await open();
    assert.deepEqual(await places(), [{ old: "one", now: "two" }]);
    await close();
    assert.equal(await unread(), false);
  });
}

test("a revision lowered by a sync does not lose the changes that come later", async () => {
  for (const [key, value] of [
    [ownKey("reviewed"), { base: 9, viewed: 9 }],
    [ownKey("seen"), 9],
  ] as const) {
    const id = create("Note\n\none");
    await read(id);
    await page.waitForLoadState("networkidle");
    await page.evaluate(([key, id, value]) => (localStorage.clear(), localStorage.setItem(key as string, JSON.stringify({ [id as string]: value }))), [key, id, value] as const);
    await read(id);
    await page.waitForLoadState("networkidle");
    agent(id, "Note\n\ntwo");
    await read(id);
    assert.equal(await count(), "1 change", key);
  }
});
