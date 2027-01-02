/** Checks in Chrome that two people write the same note: how one invites the other, what each of them sees, and how it ends. */
import assert from "node:assert/strict";
import { test } from "node:test";
import type { Page } from "playwright-core";
import { ask, person, signUp, site, visitor } from "./hosted.ts";

type Note = { id: string; content: string; revision: number };

const create = async (page: Page, content: string) => (await ask<Note>(page, "POST", "/notes", { content })).id;
const contentOf = async (page: Page, id: string) => (await ask<Note>(page, "GET", `/notes/${id}`)).content;
const open = async (page: Page, id: string) => {
  await page.goto(`${site}/notes/${id}`);
  await page.locator("article .note-text").waitFor();
};
const choose = async (page: Page, name: string) => {
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("group", { name: "Note actions" }).getByRole("button", { name, exact: true }).click();
};
const dialog = (page: Page) => page.getByRole("dialog").filter({ visible: true });
const button = (page: Page, name: string) => dialog(page).getByRole("button", { name, exact: true });
const notes = (page: Page) => page.getByRole("navigation", { name: "Notes" }).getByRole("link");
const place = (page: Page, name: string) => page.getByRole("navigation", { name: "Places" }).getByRole("button", { name: new RegExp(`^${name}\\b`) });

/** Ben has the note of anna. */
async function share(anna: Page, ben: Page, id: string, username: string) {
  await ask(anna, "POST", `/notes/${id}/invitations`, { username });
  const [{ id: invitation }] = await ask<{ id: string }[]>(ben, "GET", "/invitations");
  await ask(ben, "POST", `/invitations/${invitation}/accept`);
}

test("a person is invited by name, accepts, and both change the note at once", async () => {
  const [anna, ben] = await Promise.all([person("anna"), person("ben")]);
  const id = await create(anna, "Shopping\n\n- [ ] milk\n- [ ] bread\n\nby friday");
  await open(anna, id);
  await choose(anna, "Share");
  await dialog(anna).getByText("with its whole history").waitFor();
  await anna.keyboard.type("nobody");
  await anna.keyboard.press("Enter");
  await dialog(anna).getByRole("alert").getByText("There is no account").waitFor();
  await dialog(anna).getByRole("textbox").fill("ben");
  await button(anna, "Invite").click();
  await dialog(anna).getByText("Invited, no answer yet").waitFor();

  await ben.goto(site);
  const invitation = ben.getByRole("region", { name: "Invitation from anna" });
  await invitation.getByText("anna shares “Shopping” with you").waitFor();
  assert.equal(await notes(ben).count(), 0);
  await invitation.getByRole("button", { name: "Accept" }).click();
  await ben.waitForURL(`${site}/notes/${id}`);
  await ben.locator("article").getByText("by friday").waitFor();
  // The dialog of anna is told by a poll.
  await button(anna, "Remove ben").waitFor();
  await button(anna, "Done").click();

  // Anna writes while ben ticks.
  await anna.keyboard.press("e");
  await anna.locator("[contenteditable=true]").getByText("by friday").click();
  await anna.keyboard.press("End");
  await anna.keyboard.type(" evening");
  const ticked = ben.waitForResponse((response) => response.request().method() === "PUT" && response.ok());
  await ben.getByRole("checkbox").first().click();
  await ticked;
  await anna.getByRole("button", { name: "Done" }).click();
  await anna.locator("article").getByRole("checkbox", { checked: true }).waitFor();
  assert.equal(await contentOf(ben, id), "Shopping\n\n- [x] milk\n- [ ] bread\n\nby friday evening");
  await ben.locator("article").getByText("by friday evening").waitFor();

  await anna.goto(`${site}/notes/${id}/revisions`);
  await anna.getByRole("navigation", { name: "Versions" }).getByText("ben", { exact: true }).waitFor();
  await anna.goto(site);
  await notes(anna).getByText(", shared with ben").waitFor({ state: "attached" });
  await ben.goto(site);
  await notes(ben).getByText(", shared by anna").waitFor({ state: "attached" });
});

test("a link works for one person, also for one who makes an account by it, and not before a press", async () => {
  const owner = await person("owner");
  const id = await create(owner, "Flat\n\nprice 100");
  await open(owner, id);
  await choose(owner, "Share");
  await button(owner, "Make a link").click();
  await button(owner, "Copy link").click();
  await dialog(owner).getByText("Copied").waitFor();
  const link = await owner.evaluate(() => navigator.clipboard.readText());
  assert.ok(link.startsWith(`${site}/invite/`), link);
  await dialog(owner).getByText("Not used yet.").waitFor();

  const guest = await visitor();
  await guest.goto(link);
  await guest.getByRole("heading", { name: "owner shares a note with you" }).waitFor();
  assert.equal(await guest.getByText("Flat").count(), 0);
  await guest.getByRole("link", { name: "Create an account" }).click();
  await signUp(guest, "guest");
  await guest.getByRole("button", { name: "Accept as guest" }).click();
  await guest.locator("article").getByText("price 100").waitFor();
  await button(owner, "Remove guest").waitFor();

  const late = await visitor();
  await late.goto(link);
  await late.getByText("This invitation no longer works.").waitFor();
});

test("the shared notes are a list of their own, with its address, its tags and the way back to it", async () => {
  const [carl, dora] = await Promise.all([person("carl"), person("dora")]);
  const id = await create(carl, "Trip\n\n#travel");
  await create(carl, "Mine\n\n#travel");
  await carl.goto(site);
  await notes(carl).first().waitFor();
  assert.equal(await place(carl, "Shared").count(), 0);
  await share(carl, dora, id, "dora");

  await carl.reload();
  await place(carl, "Shared").click();
  await carl.getByRole("heading", { name: "Shared", exact: true }).waitFor();
  assert.equal(carl.url(), `${site}/?shared`);
  assert.equal(await notes(carl).count(), 1);
  const chips = carl.getByRole("group", { name: "Narrow by tag" });
  await chips.getByRole("button", { name: /and travel,/ }).click();
  await carl.waitForURL(`${site}/?shared&tags=travel`);
  assert.equal(await carl.getByRole("button", { name: "Save view" }).count(), 0);
  await carl.reload();
  await chips.getByRole("button", { name: "Remove travel" }).click();
  await notes(carl).click();
  await carl.getByRole("link", { name: "Back to Shared" }).click();
  await carl.getByRole("heading", { name: "Shared", exact: true }).waitFor();

  await carl.getByRole("link", { name: "New note" }).first().click();
  await carl.locator("[contenteditable=true]").waitFor();
  assert.equal((await carl.locator("[contenteditable=true]").innerText()).trim(), "");
});

test("a note that is taken back says so, and what was being written in it is kept", async () => {
  const [eva, finn] = await Promise.all([person("eva"), person("finn")]);
  const id = await create(eva, "Plan\n\nstart");
  await share(eva, finn, id, "finn");
  await open(finn, id);
  await finn.keyboard.press("e");
  await finn.locator("[contenteditable=true]").getByText("start").click();
  await finn.keyboard.press("End");
  await finn.keyboard.type(" of finn");

  await open(eva, id);
  await choose(eva, "Sharing");
  await button(eva, "Stop sharing").click();
  await dialog(eva).getByRole("list").waitFor({ state: "detached" });
  await finn.getByText("This note is no longer shared with you.").waitFor();
  await finn.getByRole("button", { name: "Save as my note" }).click();
  await finn.locator("article").getByText("start of finn").waitFor();
  assert.notEqual(finn.url(), `${site}/notes/${id}`);
  assert.equal(await contentOf(eva, id), "Plan\n\nstart");

  await finn.goto(`${site}/notes/${id}`);
  await finn.getByText("This note is no longer shared with you.").waitFor();
  assert.equal(await finn.getByRole("button", { name: "Save as my note" }).count(), 0);
});

test("only the owner deletes the note, and is told from whom it goes; the other can leave with a copy", async () => {
  const [gina, hugo] = await Promise.all([person("gina"), person("hugo")]);
  const first = await create(gina, "First\n\ntext");
  const second = await create(gina, "Second\n\ntext");
  for (const id of [first, second]) await share(gina, hugo, id, "hugo");

  await open(hugo, first);
  await hugo.getByRole("button", { name: "More actions" }).click();
  assert.equal(await hugo.getByRole("group", { name: "Note actions" }).getByRole("button", { name: "Delete" }).count(), 0);
  await hugo.getByRole("group", { name: "Note actions" }).getByRole("button", { name: "Sharing" }).click();
  await dialog(hugo).getByRole("heading", { name: "gina shares this note with you" }).waitFor();
  await button(hugo, "Keep a copy and leave").click();
  await hugo.waitForURL((url) => url.pathname !== `/notes/${first}`);
  await hugo.locator("article").getByText("First").waitFor();

  // Nor can the other by leaving nothing in it.
  await open(hugo, second);
  await hugo.keyboard.press("e");
  await hugo.locator("[contenteditable=true]").waitFor();
  await hugo.keyboard.press("ControlOrMeta+a");
  await hugo.keyboard.press("Backspace");
  await hugo.getByRole("button", { name: "Done" }).click();
  await hugo.getByRole("alert").getByText("Only gina can delete it.").waitFor();
  assert.equal(await hugo.getByRole("button", { name: "Delete note" }).count(), 0);
  await hugo.getByRole("button", { name: "Restore text" }).click();
  await choose(hugo, "Sharing");
  await button(hugo, "Leave").click();
  await hugo.waitForURL(`${site}/`);
  await notes(hugo).first().waitFor();
  assert.equal(await notes(hugo).count(), 1);

  await share(gina, hugo, second, "hugo");
  await open(gina, second);
  await choose(gina, "Delete");
  await dialog(gina).getByText("It goes from hugo too.").waitFor();
  await button(gina, "Delete").click();
  await gina.waitForURL(`${site}/`);
  await hugo.goto(`${site}/notes/${second}`);
  await hugo.getByText("This note is no longer shared with you.").waitFor();
});

test("an invitation is declined, and a computer gets the contents of its file", async () => {
  const [ida, jan] = await Promise.all([person("ida"), person("jan")]);
  const id = await create(ida, "Secret\n\ntext");
  await ask(ida, "POST", `/notes/${id}/invitations`, { username: "jan" });
  await jan.goto(site);
  await jan.getByRole("region", { name: "Invitation from ida" }).getByRole("button", { name: "Decline" }).click();
  await jan.getByRole("region", { name: "Invitation from ida" }).waitFor({ state: "detached" });
  assert.equal((await ask<unknown[]>(jan, "GET", "/notes")).length, 0);
  assert.deepEqual(await ask(ida, "GET", `/notes/${id}/sharing`), { members: [], invitations: [] });

  await jan.goto(`${site}/settings/access`);
  await jan.getByRole("button", { name: "New computer" }).click();
  await jan.keyboard.type("macbook");
  await jan.keyboard.press("Enter");
  const created = jan.getByRole("region", { name: "Token macbook created" });
  assert.match((await created.locator("code").first().textContent())!, new RegExp(`^url = ${site}\ntoken = witt_[A-Z2-7]{26}$`));
  await created.getByRole("button", { name: "Done" }).click();
  await jan.getByRole("button", { name: /^Revoke macbook/ }).click();
  await dialog(jan).getByText("The computer stops syncing right away.").waitFor();
});

test("the page of one account shows and changes nothing of another that signs in in the same browser", async () => {
  const first = await person("olga");
  await first.getByRole("link", { name: "New note" }).first().waitFor();
  const other = await first.context().newPage();
  const status = await other.goto(`${site}/login`).then(() =>
    other.evaluate(async () => {
      await fetch("/logout", { method: "POST" });
      return (await fetch("/signup", { method: "POST", body: new URLSearchParams({ username: "petr", password: "a password of the tests" }) })).status;
    }),
  );
  assert.equal(status, 200);
  // The next request of the old page, whatever it asks for.
  const refused = first.waitForResponse((response) => response.url().includes("/api/") && response.status() === 401);
  await refused;
  await first.getByRole("button", { name: /petr/ }).first().waitFor();
});
