/** Checks in Chrome what the person can do with a note after all of its text is erased. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, edit, openPage, page, press, site, text, type } from "./helpers.ts";

const asked = () => page.getByRole("alert").filter({ hasText: "This note is empty. Delete it?" });
const button = (name: string) => page.getByRole("button", { name, exact: true });
const erase = async () => {
  await press("ControlOrMeta+a");
  await press("Backspace");
  await button("Done").click();
  await asked().waitFor();
};
const draftOf = (id: string) => page.evaluate((id) => localStorage.getItem(`draft:${id}`), id);

test("a note left empty is deleted, and the trash has its last saved text", async () => {
  await openPage({ viewport: { width: 390, height: 800 }, hasTouch: true, isMobile: true });
  const id = create("Erased\n\nthe text before");
  await edit(id);
  await erase();
  await button("Delete note").click();
  await page.waitForURL(`${site}/`);
  assert.equal(await draftOf(id), null);

  await page.goto(`${site}/trash`);
  const deleted = page.getByRole("main").getByRole("listitem").filter({ hasText: "Erased" });
  await deleted.getByRole("button", { name: "Restore" }).click();
  await deleted.waitFor({ state: "detached" });
  assert.equal(contentOf(id), "Erased\n\nthe text before");
});

test("the text of a note left empty comes back, also after the page is opened again", async () => {
  const id = create("Kept\n\nthe text before");
  await edit(id);
  await erase();
  await page.reload();
  await text().waitFor();
  await button("Done").click();
  await button("Restore text").click();
  await page.locator("article").getByText("the text before").waitFor();
  assert.equal(await draftOf(id), null);

  // The next edit starts from that text.
  await edit(id);
  await type(" and after");
  await done();
  assert.equal(contentOf(id), "Kept\n\nthe text before and after");
});

test("a note left empty stays as it was when it cannot be deleted, and can be written again", async () => {
  const id = create("Offline\n\ntext");
  await edit(id);
  await erase();
  await page.route(`**/api/**/notes/${id}`, (route) => (route.request().method() === "DELETE" ? route.abort() : route.continue()));
  await button("Delete note").click();
  await page.getByRole("alert").filter({ hasText: "Nothing was deleted." }).waitFor();

  await text().click();
  await type("Written again");
  await page.getByRole("alert").waitFor({ state: "detached" });
  await done();
  assert.equal(contentOf(id), "Written again");
});

test("a slow deletion leaves the person on the page they went to", async () => {
  const other = create("Another one\n\ntext");
  const id = create("Slowly deleted\n\ntext");
  await edit(id);
  await erase();
  let answer = () => {};
  const held = new Promise<void>((resolve) => (answer = resolve));
  await page.route(`**/api/**/notes/${id}`, async (route) => {
    if (route.request().method() === "DELETE") await held;
    await route.continue();
  });
  await button("Delete note").click();
  await page.getByRole("link", { name: "Back to All notes" }).first().click();
  await page.getByRole("link", { name: /Another one/ }).first().click();
  await page.locator("article").getByText("Another one").waitFor();
  const deleted = page.waitForResponse((response) => response.request().method() === "DELETE");
  answer();
  await deleted;
  await page.waitForFunction((id) => localStorage.getItem(`draft:${id}`) === null, id);
  await page.waitForTimeout(300);
  assert.equal(page.url(), `${site}/notes/${other}`);
});

test("a note deleted elsewhere meanwhile counts as deleted", async () => {
  const id = create("Gone already\n\ntext");
  await edit(id);
  await erase();
  const status = await page.evaluate(async (id) => (await fetch(`/api/notes/${id}`, { method: "DELETE" })).status, id);
  assert.ok(status < 300, `${status}`);
  await button("Delete note").click();
  await page.waitForURL(`${site}/`);
  assert.equal(await draftOf(id), null);
});

test("a new note saved on the way and then erased is deleted too", async () => {
  await page.goto(`${site}/new`);
  await text().waitFor();
  await type("Saved on the way");
  const created = page.waitForResponse((response) => response.request().method() === "POST" && response.ok());
  await page.evaluate(() => window.dispatchEvent(new Event("blur")));
  await created;
  await erase();
  await button("Delete note").click();
  await page.waitForURL(`${site}/`);
  await page.goto(`${site}/trash`);
  await page.getByRole("main").getByRole("listitem").filter({ hasText: "Saved on the way" }).waitFor();
});
