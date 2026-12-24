/** Checks in Chrome what becomes of the ticked to-dos when their save meets an edit, a change, a failure or a deletion. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, page, press, read, site, text, toEnd, type } from "./helpers.ts";

const box = (name: string) => page.getByRole("checkbox", { name, exact: true });
const revisions = (id: string) => cli(["history", id]).split("\n").length;
const saved = () => page.waitForResponse((response) => response.request().method() === "PUT");

test("a tick leaves the draft of another tab alone", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await page.evaluate((id) => localStorage.setItem(`draft:${id}`, "of another tab"), id);
  const answer = saved();
  await box("one").click();
  await answer;
  await page.waitForTimeout(100);
  assert.equal(await page.evaluate((id) => localStorage.getItem(`draft:${id}`), id), "of another tab");
});

test("ticks that an edit started from are kept when the server is gone", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await page.route("**/api/notes/*", (route) => (route.request().method() === "PUT" ? route.abort() : route.continue()));
  await box("one").click();
  await press("e");
  await page.getByText("Your text is kept in this browser").waitFor();
  assert.match((await page.evaluate((id) => localStorage.getItem(`draft:${id}`), id))!, /\[x\] one/);
});

test("a tick whose first save failed stays when the next one makes it", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  let puts = 0;
  await page.route("**/api/notes/*", async (route) => {
    if (route.request().method() !== "PUT" || puts++ > 0) return route.continue();
    await new Promise((resolve) => setTimeout(resolve, 300));
    await route.abort();
  });
  const answer = saved();
  await box("one").click();
  await page.evaluate(() => {
    window.dispatchEvent(new Event("blur"));
    window.dispatchEvent(new Event("blur"));
  });
  await answer;
  await page.waitForTimeout(100);
  assert.equal(await box("one").isChecked(), true);
  assert.equal(await page.getByText("Could not save").count(), 0);
  assert.match(contentOf(id), /\[x\] one/);
  assert.equal(puts, 2);
});

test("an edit goes on from the ticks, also while they are being saved", async () => {
  const id = create("Todo\n\n- [ ] one\n\nend");
  await read(id);
  await page.route("**/api/notes/*", async (route) => {
    if (route.request().method() === "PUT") await new Promise((resolve) => setTimeout(resolve, 500));
    await route.continue();
  });

  await box("one").click();
  // The focus is on the box.
  await press("e");
  await text().waitFor();
  await toEnd();
  await type("!");
  await done();
  assert.equal(contentOf(id), "Todo\n\n- [x] one\n\nend!");
  assert.equal(revisions(id), 3);
});

test("a tick on a note that has changed is taken back, and the new text is shown", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  // The page does not hear of the change before the save.
  await page.route("**/api/notes/*", (route) => (route.request().method() === "GET" ? route.abort() : route.continue()));
  cli(["write", id], "Todo\n\n- [ ] zero\n- [ ] one");
  const answer = saved();
  await box("one").click();
  assert.equal((await answer).status(), 409);
  await page.unroute("**/api/notes/*");

  await page.getByText("The note was changed meanwhile. Tick the last to-dos again.").first().waitFor();
  await box("zero").waitFor();
  assert.equal(await box("one").isChecked(), false);
  assert.equal(contentOf(id), "Todo\n\n- [ ] zero\n- [ ] one");

  const next = saved();
  await box("one").click();
  await next;
  assert.equal(contentOf(id), "Todo\n\n- [ ] zero\n- [x] one");
});

test("a tick that cannot be saved is taken back, and does not hold the person", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await page.route("**/api/notes/*", (route) => (route.request().method() === "PUT" ? route.abort() : route.continue()));
  await box("one").click();
  await page.getByText("Could not save. Tick the last to-dos again.").first().waitFor();
  assert.equal(await box("one").isChecked(), false);
  assert.equal(page.url(), `${site}/notes/${id}`);

  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("link", { name: "History" }).click();
  await page.waitForURL(/revisions/);
});

test("a note with a fresh tick can be deleted", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  // The save is still on its way when the note is gone.
  await page.route("**/api/notes/*", async (route) => {
    if (route.request().method() === "PUT") await new Promise((resolve) => setTimeout(resolve, 1000));
    await route.continue().catch(() => {});
  });
  await box("one").click();
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Delete" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click();
  await page.waitForURL(`${site}/`);
});
