/** Checks in Chrome what people who work on the same note, or in the same browser, see of each other. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, edit, ownKey, page, press, read, site, text, toEnd, type } from "./helpers.ts";
import { count, open, panel } from "./review-helpers.ts";

const saved = () => page.waitForResponse((response) => response.request().method() === "PUT" && response.ok());
const lookAway = () => page.evaluate(() => window.dispatchEvent(new Event("blur")));

test("an edit keeps the lines that others change meanwhile, also when it goes on after a save", async () => {
  const id = create("Flat\n\nprice 100\n\nend");
  await edit(id);
  cli(["write", id], "Flat\n\nprice 90\n\nend");
  await type(" one");
  let answer = saved();
  await lookAway();
  await answer;
  assert.equal(contentOf(id), "Flat\n\nprice 90\n\nend one");

  // The editor does not show their line, and must not take it out.
  await type(" two");
  answer = saved();
  await lookAway();
  await answer;
  assert.equal(contentOf(id), "Flat\n\nprice 90\n\nend one two");

  await type(" three");
  await done();
  await page.locator("article").getByText("price 90").waitFor();
  assert.equal(contentOf(id), "Flat\n\nprice 90\n\nend one two three");

  await press("e");
  await text().waitFor();
  await toEnd();
  await type("!");
  await done();
  assert.equal(contentOf(id), "Flat\n\nprice 90\n\nend one two three!");
});

test("of a line that others changed too the last text stays, with their other lines, and the history has theirs", async () => {
  const id = create("Flat\n\nprice 100");
  await edit(id);
  cli(["write", id], "Flat\n\nprice 90\ncall Ivan");
  await type("0");
  await done();
  await page.locator("article").getByText("call Ivan").waitFor();
  assert.equal(contentOf(id), "Flat\n\nprice 1000\ncall Ivan");
  assert.match(cli(["read", id, "--rev", "2"]), /price 90/);
});

test("text whose save had no answer is in the note once, also when the edit goes on and others change the note", async () => {
  const id = create("List\n\na");
  await edit(id);
  await page.route("**/api/notes/*", async (route) => {
    if (route.request().method() !== "PUT") return route.continue();
    // The server has it, and the page does not hear of that.
    await route.fetch();
    await route.abort();
  });
  await press("Enter");
  await type("b");
  const lost = page.waitForEvent("requestfailed");
  await lookAway();
  await lost;
  assert.equal(contentOf(id), "List\n\na\nb");
  await page.unroute("**/api/notes/*");
  cli(["write", id], "List of anna\n\na\nb");

  await type("read");
  await press("Enter");
  await type("c");
  await done();
  assert.equal(contentOf(id), "List of anna\n\na\nbread\nc");
});

test("a page closed during a save opens the note with its text once, after others have added theirs", async () => {
  const id = create("List\n\na");
  await edit(id);
  await page.route("**/api/notes/*", async (route) => {
    if (route.request().method() !== "PUT") return route.continue();
    await route.fetch();
    await route.abort();
  });
  await press("Enter");
  await type("b");
  const lost = page.waitForEvent("requestfailed");
  await lookAway();
  await lost;
  await page.unroute("**/api/notes/*");
  cli(["write", id], "List\n\na\nb\nby anna");

  await page.goto(`${site}/notes/${id}`);
  await text().waitFor();
  await done();
  assert.equal(contentOf(id), "List\n\na\nb\nby anna");
});

test("a save that had no answer does not undo what others made of its text", async () => {
  const id = create("Flat\n\nprice 1");
  await edit(id);
  await page.route("**/api/notes/*", async (route) => {
    if (route.request().method() !== "PUT") return route.continue();
    await route.fetch();
    await route.abort();
  });
  await type("5");
  const lost = page.waitForEvent("requestfailed");
  await lookAway();
  await lost;
  await page.unroute("**/api/notes/*");
  assert.equal(contentOf(id), "Flat\n\nprice 15");
  cli(["write", id], "Flat\n\nprice 17");

  await done();
  assert.equal(contentOf(id), "Flat\n\nprice 17");
});

test("a save that was merged and had no answer does not undo what others made of its line", async () => {
  const id = create("Flat\n\nprice 1");
  await edit(id);
  cli(["write", id], "House\n\nprice 1");
  await page.route("**/api/notes/*", async (route) => {
    if (route.request().method() !== "PUT") return route.continue();
    const response = await route.fetch();
    if (response.ok()) await route.abort();
    else await route.fulfill({ response });
  });
  await type("5");
  const lost = page.waitForEvent("requestfailed");
  await lookAway();
  await lost;
  await page.unroute("**/api/notes/*");
  assert.equal(contentOf(id), "House\n\nprice 15");
  cli(["write", id], "House\n\nprice 17");

  await press("Enter");
  await type("garden");
  await done();
  assert.equal(contentOf(id), "House\n\nprice 17\ngarden");
});

test("the history and the review tell another person from the one who reads, and keep their versions apart", async () => {
  const id = create("Flat\n\none");
  await read(id);
  await page.waitForLoadState("networkidle");
  for (const words of ["two", "three", "four"]) cli(["write", id], `Flat\n\n${words}`);
  // As the server would tell of two versions of the person, one of them between two of anna.
  await page.route("**/api/notes/*/revisions", async (route) => {
    const response = await route.fetch();
    const actorOf = (number: number) => (number === 3 ? { type: "user" } : { type: "user", id: "anna" });
    await route.fulfill({ response, json: (await response.json()).map((revision: { number: number }) => ({ ...revision, source: "web", actor: actorOf(revision.number) })) });
  });
  await page.reload();
  assert.equal(await count(), "1 change");
  await open();
  await panel().getByText("anna").waitFor();

  await page.goto(`${site}/notes/${id}/revisions`);
  const versions = page.getByRole("navigation", { name: "Versions" }).getByRole("listitem");
  await versions.first().waitFor();
  // Her first two are one sitting.
  assert.equal(await versions.count(), 3);
  assert.equal(await versions.filter({ hasText: "anna" }).count(), 2);
});

test("accounts in one browser have their own drafts and marks, and the first gets what was kept before", async () => {
  const id = create("Mine\n\ntext");
  await page.goto(site);
  await page.evaluate((id) => {
    localStorage.clear();
    localStorage.setItem("draft:new", JSON.stringify({ text: { content: "an old draft" } }));
    localStorage.setItem("seen", JSON.stringify({ [id]: 1 }));
  }, id);
  await page.goto(`${site}/new`);
  await text().getByText("an old draft").waitFor();
  const kept = () => page.evaluate(() => Object.keys(localStorage).filter((key) => /draft|seen/.test(key)).sort());
  assert.deepEqual(await kept(), [ownKey("draft:new"), ownKey("seen")]);

  // Another person signs in in another tab.
  const other = await page.context().newPage();
  await page.context().clearCookies();
  await other.goto(`${site}/signup`);
  await other.getByLabel("Username").fill("anna");
  await other.getByLabel("Password").fill("a password of the tests");
  await other.getByRole("button", { name: "Create account" }).click();
  await other.waitForURL(`${site}/`);
  await other.goto(`${site}/new`);
  await other.locator("[contenteditable=true]").waitFor();
  assert.equal((await other.locator("[contenteditable=true]").innerText()).trim(), "");

  // The page of the first one becomes that of the second, and the draft stays with the first.
  await page.getByText("an old draft").waitFor({ state: "detached", timeout: 12_000 });
  assert.ok((await kept()).includes(ownKey("draft:new")));
  assert.equal((await kept()).filter((key) => key.includes("draft")).length, 1);
});
