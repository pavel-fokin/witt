/** Checks in Chrome that the page says which notes the person has read, and shows who has read a note. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { apiToken, cli, create, done, openPage, page, press, site, text, type } from "./helpers.ts";

/**
 * Stops the clock of the page, which only `after` then moves, and returns what the page says it has read, each as the id
 * and the revision.
 */
async function watch() {
  const start = Date.now();
  await page.clock.install({ time: start });
  await page.clock.pauseAt(start + 1000);
  const told: string[] = [];
  page.on("request", (request) => {
    const [, id] = /\/api\/notes\/(\w+)\/reads$/.exec(request.url()) ?? [];
    if (id && request.method() === "POST") told.push(`${id} ${request.postDataJSON().revision}`);
  });
  return told;
}

/** Moves the clock, and waits until the requests that this has made are seen. */
async function after(seconds: number) {
  await page.clock.runFor(seconds * 1000);
  await page.evaluate(() => fetch("/api/user").then(() => {}));
}

const shows = (words: string) => page.locator("article .note-text").getByText(words).waitFor();

async function go(path: string, words: string) {
  await page.goto(`${site}${path}`);
  await shows(words);
}

/** Goes there within the page, as a link of it would. */
async function follow(path: string, words: string) {
  await page.evaluate((path) => {
    history.pushState(null, "", path);
    dispatchEvent(new PopStateEvent("popstate"));
  }, path);
  await shows(words);
}

/** Hides or shows the tab. Showing it also loads the note again. */
const tab = (state: DocumentVisibilityState) =>
  page.evaluate((state) => {
    Object.defineProperty(document, "visibilityState", { configurable: true, get: () => state });
    document.dispatchEvent(new Event("visibilitychange"));
  }, state);

const counter = () => page.getByRole("button", { name: /^\d+ reads?$/ });

test("a note on the screen for 5 seconds is read once, however long it stays, and again when an agent changes it", async () => {
  const id = create("Long stay\n\nfirst");
  cli(["write", id], "Long stay\n\nsecond");
  const told = await watch();
  await go(`/notes/${id}`, "second");
  await after(4.5);
  assert.deepEqual(told, []);
  await after(1);
  assert.deepEqual(told, [`${id} 2`]);

  await page.clock.fastForward("01:00:00");
  await after(10);
  assert.deepEqual(told, [`${id} 2`]);

  for (const [words, revision] of [["third", 3], ["fourth", 4]] as const) {
    cli(["write", id], `Long stay\n\n${words}`);
    await tab("visible");
    await shows(words);
    await after(4);
    assert.equal(told.length, revision - 2);
    await after(600);
    assert.deepEqual(told.slice(revision - 2), [`${id} ${revision}`]);
  }
});

test("the revision said is that of the text on the screen when it is said", async () => {
  const id = create("Changing\n\nfirst");
  const told = await watch();
  await go(`/notes/${id}`, "first");
  await after(1);
  cli(["write", id], "Changing\n\nsecond");
  await tab("visible");
  await shows("second");
  await after(5);
  assert.deepEqual(told, [`${id} 2`]);
});

test("passing by is no read, and a note opened again is read again, also after a reload", async () => {
  const a = create("First of two\n\nalpha");
  const b = create("Second of two\n\nbeta");
  const told = await watch();
  await go(`/notes/${a}`, "alpha");
  await after(2);
  await follow(`/notes/${b}`, "beta");
  await after(60);
  assert.deepEqual(told, [`${b} 1`]);
  await follow(`/notes/${a}`, "alpha");
  await after(60);
  await follow(`/notes/${b}`, "beta");
  await after(60);
  assert.deepEqual(told, [`${b} 1`, `${a} 1`, `${b} 1`]);

  await page.reload();
  await shows("beta");
  await after(6);
  assert.deepEqual(told, [`${b} 1`, `${a} 1`, `${b} 1`, `${b} 1`]);
});

test("time in a hidden tab does not count", async () => {
  const id = create("In the background\n\ntext");
  const told = await watch();
  await page.addInitScript(() => Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "hidden" }));
  await go(`/notes/${id}`, "text");
  await after(60);
  assert.deepEqual(told, []);

  await tab("visible");
  await after(3);
  await tab("hidden");
  await after(60);
  await tab("visible");
  await after(1.5);
  assert.deepEqual(told, []);
  await after(1);
  assert.deepEqual(told, [`${id} 1`]);
  await tab("hidden");
  await tab("visible");
  await after(60);
  assert.deepEqual(told, [`${id} 1`]);
});

test("a text of an agent has 5 seconds of its own, and is not read behind an edit", async () => {
  const id = create("Meanwhile\n\nfirst");
  const told = await watch();
  await go(`/notes/${id}`, "first");
  await after(4);
  cli(["write", id], "Meanwhile\n\nsecond");
  await tab("visible");
  await shows("second");
  await after(3);
  assert.deepEqual(told, []);

  await press("e");
  await text().waitFor();
  cli(["write", id], "Meanwhile\n\nthird");
  await tab("visible");
  await after(60);
  assert.deepEqual(told, [`${id} 2`]);
  await done();
  await shows("third");
  await after(10);
  assert.deepEqual(told, [`${id} 2`, `${id} 3`]);
});

test("editing is the same opening", async () => {
  const id = create("Edited\n\ntext");
  const told = await watch();
  await go(`/notes/${id}`, "text");
  await after(2);
  await press("e");
  await text().waitFor();
  await type("more ");
  await after(600);
  assert.deepEqual(told, [`${id} 1`]);
  await done();
  await after(60);
  assert.equal(told.length, 1);
});

test("an old version that is opened is read, and the list of versions and the review of changes are not", async () => {
  const id = create("Versions\n\nfirst");
  const other = create("Other\n\nanother");
  const told = await watch();
  await go(`/notes/${id}`, "first");
  await after(6);
  cli(["write", id], "Versions\n\nsecond", "codex");
  await after(6);
  await shows("second");
  await page.getByRole("button", { name: /^1 change/ }).click();
  await page.getByRole("complementary", { name: "Changes" }).waitFor();
  await after(60);
  // The second is the text that came, not the review.
  assert.deepEqual(told, [`${id} 1`, `${id} 2`]);

  // Beside the list, on a wide screen, is the note as it is now.
  await follow(`/notes/${id}/revisions`, "second");
  await after(60);
  assert.deepEqual(told, [`${id} 1`, `${id} 2`]);

  await follow(`/notes/${id}/revisions/1`, "first");
  await after(6);
  // Another note at the same revision.
  await follow(`/notes/${other}/revisions/1`, "another");
  await after(6);
  await follow(`/notes/${id}/revisions/1`, "first");
  await after(6);
  await follow(`/notes/${id}/revisions/2`, "second");
  await after(60);
  assert.deepEqual(told, [`${id} 1`, `${id} 2`, `${id} 1`, `${other} 1`, `${id} 1`, `${id} 2`]);
});

test("the list of versions on a screen of its own is no read", async () => {
  const id = create("On a phone\n\ntext");
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const told = await watch();
  await page.goto(`${site}/notes/${id}/revisions`);
  await page.getByRole("navigation", { name: "Versions" }).waitFor();
  await after(60);
  assert.deepEqual(told, []);
});

test("a read that the server does not get is not said, and tried again until it does", async () => {
  const id = create("Unheard\n\ntext");
  const told = await watch();
  await page.route("**/reads", (route) => (route.request().method() === "POST" ? route.abort() : route.continue()));
  await go(`/notes/${id}`, "text");
  await after(6);
  assert.deepEqual(told, [`${id} 1`]);
  assert.equal(await page.getByRole("alert").count(), 0);
  // Not in a hidden tab, and not more often than every 5 seconds.
  await tab("hidden");
  await after(60);
  assert.equal(told.length, 1);
  await tab("visible");
  await after(3);
  assert.equal(told.length, 1);
  await after(3);
  assert.equal(told.length, 2);

  await page.unroute("**/reads");
  await after(6);
  await after(60);
  assert.deepEqual(told, [`${id} 1`, `${id} 1`, `${id} 1`]);
  await shows("text");
});

test("a note that nobody read has no count, and the person's read appears without moving the text", async () => {
  const id = create("Nobody yet\n\nfirst paragraph");
  await watch();
  await go(`/notes/${id}`, "first paragraph");
  await after(1);
  assert.equal(await counter().count(), 0);
  const top = () => page.locator("article .note-text p").last().evaluate((p) => p.getBoundingClientRect().top);
  const before = await top();

  await after(5);
  await after(5); // the next load of the page
  await page.getByRole("button", { name: "1 read", exact: true }).waitFor();
  assert.equal(await top(), before);
});

// As one that the next load of the page has cut off.
test("an answer for the count with nothing in it changes nothing", async () => {
  const id = create("Cut off\n\ntext");
  cli(["read", id]);
  await watch();
  await go(`/notes/${id}`, "text");
  await counter().waitFor();
  await page.route("**/reads", (route) => (route.request().method() === "GET" ? route.fulfill({ status: 200, body: "" }) : route.continue()));
  const answered = page.waitForResponse((response) => response.url().endsWith("/reads") && response.request().method() === "GET");
  await after(5);
  await (await answered).finished();
  await after(1);
  assert.equal(await counter().count(), 1);
  await shows("text");
});

test("a press on the count shows who read the note, how often and when last, and an edit hides it", async () => {
  const id = create("Read by many\n\ntext");
  cli(["read", id], undefined, "claude-code_1");
  cli(["read", id], undefined, "claude-code_1");
  cli(["read", id]);
  const byProgram = await fetch(`${site}/api/notes/${id}`, { headers: { Authorization: `Bearer ${apiToken}` } });
  assert.equal(byProgram.status, 200);
  const told = await watch();
  await go(`/notes/${id}`, "text");
  await after(6);
  await after(5);
  assert.deepEqual(told, [`${id} 1`]);

  const button = page.getByRole("button", { name: "5 reads" });
  await button.waitFor();
  const who = page.getByRole("table", { name: "Who read this note" });
  assert.equal(await who.count(), 0);
  await button.focus();
  await press("Enter");
  const rows = await who.locator("tbody tr").evaluateAll((all) => all.map((row) => [...row.children].map((cell) => cell.textContent!.replace(/\d\d:\d\d$/, ""))));
  assert.deepEqual(rows, [
    ["You", "1", "Today, "],
    ["claude-code", "2", "Today, "],
    ["API", "1", "Today, "],
    ["Unknown", "1", "Today, "],
  ]);
  // A double click on it, or on the count, is no edit; one on the room under them is.
  await who.dblclick();
  await press("Escape");
  assert.equal(await who.count(), 0);
  await button.dblclick();
  await after(1);
  assert.equal(await text().count(), 0);
  const box = (await button.boundingBox())!;
  await page.mouse.dblclick(box.x + 200, box.y + 150);
  await text().waitFor();
  assert.equal(await counter().count(), 0);
  await done();

  await press("e");
  await text().waitFor();
  assert.equal(await counter().count(), 0);
});
