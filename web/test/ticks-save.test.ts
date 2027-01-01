/** Checks in Chrome what becomes of the ticked to-dos when their save meets an edit, a change, a failure or a deletion. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, draftOf, page, press, putDraft, read, site, text, toEnd, type } from "./helpers.ts";

const box = (name: string) => page.getByRole("checkbox", { name, exact: true });
const revisions = (id: string) => cli(["history", id]).split("\n").length;
const saved = () => page.waitForResponse((response) => response.request().method() === "PUT");

test("a tick leaves the draft of another tab alone", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await putDraft(id, "of another tab");
  const answer = saved();
  await box("one").click();
  await answer;
  await page.waitForTimeout(100);
  assert.equal(await draftOf(id), "of another tab");
});

test("ticks that an edit started from are kept when the server is gone", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await page.route("**/api/notes/*", (route) => (route.request().method() === "PUT" ? route.abort() : route.continue()));
  await box("one").click();
  await press("e");
  await page.getByText("Your text is kept in this browser").waitFor();
  assert.match((await draftOf(id))!, /\[x\] one/);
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

/** Another text comes into the note, and the page does not hear of it before its next save. */
async function changeUnseen(id: string, content: string) {
  await page.route("**/api/notes/*", (route) => (route.request().method() === "GET" ? route.abort() : route.continue()));
  cli(["write", id], content);
}

test("a tick on a note that has changed elsewhere is saved with that change, which then shows", async () => {
  const id = create("Todo\n\n- [ ] one\n- [ ] two");
  await read(id);
  await changeUnseen(id, "Todo\n\n- [ ] zero\n- [ ] one\n- [x] two");
  await box("one").click();
  await box("zero").waitFor();
  assert.equal(await box("one").isChecked(), true);
  assert.equal(await box("two").isChecked(), true);
  assert.equal(contentOf(id), "Todo\n\n- [ ] zero\n- [x] one\n- [x] two");

  const next = saved();
  await box("zero").click();
  assert.equal((await next).status(), 200);
  assert.equal(contentOf(id), "Todo\n\n- [x] zero\n- [x] one\n- [x] two");
});

test("a tick of a to-do that is gone is taken back, and the new text is shown", async () => {
  const id = create("Todo\n\n- [ ] one\n- [ ] two");
  await read(id);
  await changeUnseen(id, "Todo\n\n- [ ] two");
  await box("one").click();
  await page.getByText("The note was changed meanwhile. Tick the last to-dos again.").first().waitFor();
  await page.unroute("**/api/notes/*");
  await box("one").waitFor({ state: "detached" });
  assert.equal(contentOf(id), "Todo\n\n- [ ] two");
});

test("ticks stay without the server, and are saved when it is back", async () => {
  const id = create("Todo\n\n- [ ] one\n- [ ] two");
  await read(id);
  await page.route("**/api/**", (route) => route.abort());
  await box("one").click();
  await page.getByText("Cannot reach the server. Keep this note open").first().waitFor();
  await box("two").click();
  await page.waitForTimeout(4000);
  assert.equal(await box("one").isChecked(), true);
  assert.equal(await box("two").isChecked(), true);
  assert.equal(contentOf(id), "Todo\n\n- [ ] one\n- [ ] two");

  // Another has ticked one of them, and added one.
  cli(["write", id], "Todo\n\n- [x] one\n- [ ] two\n- [ ] three");
  await page.unroute("**/api/**");
  await page.evaluate(() => window.dispatchEvent(new Event("online")));
  await page.getByText("Ticks saved").first().waitFor();
  await box("three").waitFor();
  assert.equal(contentOf(id), "Todo\n\n- [x] one\n- [x] two\n- [ ] three");
});

test("ticks that wait for the server are tried once more when the person leaves the note", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await page.route("**/api/notes/*", (route) => (route.request().method() === "PUT" ? route.abort() : route.continue()));
  await box("one").click();
  await page.getByText("Cannot reach the server. Keep this note open").first().waitFor();
  await page.unroute("**/api/notes/*");

  const answer = saved();
  await page.getByRole("link", { name: "New note" }).first().click();
  await text().waitFor();
  assert.equal((await answer).status(), 200);
  assert.equal(contentOf(id), "Todo\n\n- [x] one");
});

test("a tick taken back while the server is gone is not said to be saved", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await page.route("**/api/**", (route) => route.abort());
  await box("one").click();
  await page.getByText("Cannot reach the server. Keep this note open").first().waitFor();
  await box("one").click();
  await page.waitForTimeout(6000);
  assert.equal(await page.getByText("Ticks saved").count(), 0);
  assert.equal(await box("one").isChecked(), false);

  await page.unroute("**/api/**");
  await page.evaluate(() => window.dispatchEvent(new Event("online")));
  await page.getByText("Ticks saved").first().waitFor();
  assert.equal(contentOf(id), "Todo\n\n- [ ] one");
});

test("a tick taken back after a save with no answer stays so, and the next tick keeps it", async () => {
  const id = create("Todo\n\n- [ ] one\n- [ ] two");
  await read(id);
  await page.route("**/api/notes/*", async (route) => {
    if (route.request().method() === "PUT") await route.fetch();
    return route.request().method() === "PUT" ? route.abort() : route.continue();
  });
  await box("one").click();
  await page.getByText("Cannot reach the server. Keep this note open").first().waitFor();
  assert.equal(contentOf(id), "Todo\n\n- [x] one\n- [ ] two");
  const loaded = page.waitForResponse((response) => response.url().endsWith(`/api/notes/${id}`) && response.request().method() === "GET");
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await loaded;

  await box("one").click();
  await page.waitForTimeout(200);
  assert.equal(await box("one").isChecked(), false);
  await box("two").click();
  await page.unroute("**/api/notes/*");
  await page.getByText("Ticks saved").first().waitFor();
  assert.equal(contentOf(id), "Todo\n\n- [ ] one\n- [x] two");
});

test("a tick that the server refuses is taken back, and does not hold the person", async () => {
  const id = create("Todo\n\n- [ ] one");
  await read(id);
  await page.route("**/api/notes/*", (route) => (route.request().method() === "PUT" ? route.fulfill({ status: 400, json: { error: "no" } }) : route.continue()));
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
