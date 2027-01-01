/** Checks in Chrome the saved views: how one is made, opened, left, renamed and deleted, as a person sees them. */
import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import { cli, create, openPage, page, press, read, site, type } from "./helpers.ts";
import { back, boxOf, button, chip, desktop, dialog, fill, focusIs, heading, offered, openTag, phone, place, places } from "./list-helpers.ts";

const saveButton = () => page.getByRole("button", { name: "Save view", exact: true });
const actions = () => page.getByRole("button", { name: "View actions" });
const nameDialog = (name: "Save view" | "Rename view" = "Save view") => page.getByRole("dialog", { name });
const nameField = () => page.getByRole("textbox", { name: "Name" });
const submit = () => page.getByRole("dialog").getByRole("button", { name: "Save", exact: true });
const inPanel = () => places().getByRole("list", { name: "Views" }).getByRole("button");
const view = (name: string) => inPanel().filter({ hasText: name });
const names = () => inPanel().evaluateAll((all) => all.map((one) => one.firstChild!.textContent));
/** What the panel marks as where the person is. */
const marked = () => places().locator("[aria-current=true]").evaluateAll((rows) => rows.map((row) => row.firstElementChild!.textContent));

const api = (method: string, path: string, body?: unknown) =>
  page.context().request.fetch(`${site}/api/views${path}`, { method, data: body, headers: { "Content-Type": "application/json" } });
/** Makes views as another device would. */
const make = async (...views: [name: string, ...tags: string[]][]) => {
  for (const [name, ...tags] of views) assert.equal((await api("POST", "", { name, tags })).status(), 201);
};

const saveAs = async (name: string) => {
  await saveButton().click();
  await nameField().fill(name);
  await press("Enter");
  await nameDialog().waitFor({ state: "hidden" });
};

const act = async (what: "Rename view" | "Delete view") => {
  await actions().click();
  await page.getByRole("group", { name: "View actions" }).getByRole("button", { name: what }).click();
};

beforeEach(async () => {
  for (const { id } of await (await api("GET", "")).json()) await api("DELETE", `/${id}`);
});

test("an empty view explains its tags even when there are no notes at all", async () => {
  await make(["Reading", "books", "work"]);
  await desktop();
  await page.goto(site);
  await view("Reading").click();
  await page.getByText("New notes in this view automatically get #books #work.").waitFor();
});

test("a chosen tag is saved as a view, with its name offered, and the view opens from the panel and by its tag", async () => {
  fill([[3, "skill"]]);
  await desktop();
  await page.goto(site);
  await heading("All notes").waitFor();
  assert.equal(await saveButton().count(), 0);
  assert.equal(await inPanel().count(), 0);

  await openTag("skill");
  await saveButton().click();
  await focusIs("Name");
  assert.equal(await nameField().inputValue(), "skill");
  // What is typed takes the place of the offered name.
  await type("Навыки");
  assert.equal(await nameField().inputValue(), "Навыки");
  await press("Enter");
  await focusIs("Навыки");
  assert.deepEqual(await names(), ["Навыки"]);
  assert.deepEqual(await marked(), ["Навыки"]);
  assert.equal(await saveButton().count(), 0);

  await place("All notes").click();
  await heading("All notes").waitFor();
  assert.equal(await actions().count(), 0);
  await openTag("skill");
  await heading("Навыки").waitFor();
  await chip("Remove skill").click();
  await heading("All notes").waitFor();
  await view("Навыки").click();
  await heading("Навыки").waitFor();
  await chip("Remove skill").waitFor();

  await page.reload();
  await heading("Навыки").waitFor();
  assert.deepEqual(await names(), ["Навыки"]);
  assert.deepEqual(await marked(), ["Навыки"]);
});

test("a view needs a name that no other has, and the focus goes back after Cancel and Escape", async () => {
  fill([[2, "named other"]]);
  await make(["Taken", "other"]);
  await desktop();
  await page.goto(site);
  await openTag("named");

  await saveButton().click();
  await nameField().fill("  ");
  assert.ok(await submit().isDisabled());
  await nameField().fill("taken ");
  await page.getByRole("alert").filter({ hasText: "There is a view with this name." }).waitFor();
  assert.ok(await submit().isDisabled());
  await press("Enter");
  assert.ok(await nameDialog().isVisible());

  await page.getByRole("button", { name: "Cancel" }).click();
  await focusIs("Save view");
  await press("Enter");
  await nameDialog().waitFor();
  assert.equal(await nameField().inputValue(), "named");
  await press("Escape");
  await focusIs("Save view");
  assert.deepEqual(await names(), ["Taken"]);
});

test("a view that cannot be saved keeps its dialog and name", async () => {
  fill([[2, "offline"]]);
  await desktop();
  await page.goto(site);
  await openTag("offline");
  await saveButton().click();
  await nameField().fill("Kept name");
  await page.route("**/api/views", (route) => (route.request().method() === "POST" ? route.abort() : route.continue()));
  await press("Enter");
  await page.getByRole("alert").filter({ hasText: "The view was not saved." }).waitFor();
  assert.equal(await nameField().inputValue(), "Kept name");
  await page.unroute("**/api/views");
  await submit().click();
  await focusIs("Kept name");
});

test("a slow save does not close a dialog opened after it", async () => {
  fill([[2, "slow"], [2, "quick"]]);
  await desktop();
  await page.goto(site);
  await openTag("slow");
  await saveButton().click();
  let answer = () => {};
  const held = new Promise<void>((resolve) => (answer = resolve));
  await page.route("**/api/views", async (route) => {
    if (route.request().method() === "POST") await held;
    await route.continue();
  });
  await press("Enter");
  await press("Escape");
  await nameDialog().waitFor({ state: "hidden" });
  await openTag("quick");
  await saveButton().click();
  await nameField().fill("Still typed");
  answer();
  // The page behind the dialog is hidden from roles.
  await page.locator("[aria-label=Views] button", { hasText: "slow" }).waitFor();
  assert.ok(await nameDialog().isVisible());
  assert.equal(await nameField().inputValue(), "Still typed");
  await page.unroute("**/api/views");
});

test("adding a tag clears the selection until the tags match a view", async () => {
  fill([[11, "base"], [4, "base extra"]]);
  await make(["Base", "base"]);
  await desktop();
  await page.goto(site);
  await view("Base").click();
  await heading("Base").waitFor();
  await chip(/^Narrow to base and extra,/).click();
  await heading("4 notes").waitFor();
  assert.deepEqual(await marked(), []);
  await saveButton().waitFor();

  await view("Base").click();
  await heading("Base").waitFor();
  assert.deepEqual(await marked(), ["Base"]);
  assert.equal(await chip(/^Remove/).count(), 1);
});

test("all views stay in creation order and only an exact match is marked, in either tag order", async () => {
  fill([[3, "work"], [2, "work idea"], [1, "work idea plan"]]);
  await make(["Projects", "idea", "work"], ["Work", "work"], ["Ideas", "idea"]);
  for (const open of [phone, desktop]) {
    await open();
    await page.goto(site);
    await heading("All notes").waitFor();
    if (open === phone) await button().click();
    assert.deepEqual(await names(), ["Projects", "Work", "Ideas"]);
    await view("Work").click();
    await heading("Work").waitFor();
    assert.equal(await page.getByRole("group", { name: /^Views in / }).count(), 0);
    await chip(/and idea,/).click();
    await heading("Projects").waitFor();
    if (open === phone) await button().click();
    assert.deepEqual(await marked(), ["Projects"]);
    await view("Projects").click();
    await heading("Projects").waitFor();
    assert.deepEqual((await offered()).slice(0, 2), ["idea", "work"]);
  }

  await chip(/and plan,/).click();
  await saveAs("Plans");
  await focusIs("Plans");
  assert.deepEqual(await names(), ["Projects", "Work", "Ideas", "Plans"]);
  assert.deepEqual(await marked(), ["Plans"]);
});

test("a poll that removes the focused view leaves focus on the heading or in the open panel", async () => {
  for (const open of [desktop, phone]) {
    await make(["Gone", "gone"]);
    await open();
    await page.goto(site);
    await heading("All notes").waitFor();
    if (open === phone) await button().click();
    await view("Gone").focus();
    const [{ id }] = await (await api("GET", "")).json();
    await api("DELETE", `/${id}`);
    await view("Gone").waitFor({ state: "detached" });
    if (open === phone) assert.ok(await place("All notes").evaluate((row) => row === document.activeElement));
    else await focusIs("All notes");
  }
});

test("a view is renamed and deleted from its menu, and Undo brings it back to its place", async () => {
  fill([[2, "first"], [2, "second"]]);
  await make(["First", "first"], ["Second", "second"]);
  for (const open of [phone, desktop]) {
    await open();
    await page.goto(site);
    if (open === phone) await button().click();
    await view("First").click();
    await dialog().waitFor({ state: "hidden" });

    await act("Rename view");
    await nameDialog("Rename view").waitFor();
    assert.equal(await nameField().inputValue(), "First");
    await press("Escape");
    await focusIs("View actions");
    await act("Rename view");
    await nameField().fill("Changed");
    await press("Enter");
    await focusIs("Changed");

    await act("Delete view");
    await page.getByText("View deleted. Your notes are unchanged.").first().waitFor();
    // The choice stays, now without a name.
    await focusIs("2 notes");
    await chip("Remove first").waitFor();
    await saveButton().waitFor();
    assert.deepEqual((await (await api("GET", "")).json()).map((one: { name: string }) => one.name), ["Second"]);
    await page.getByRole("button", { name: "Undo" }).click();
    await focusIs("Changed");
    assert.equal(await page.getByRole("button", { name: "Undo" }).count(), 0);
    if (open === phone) await button().click();
    assert.deepEqual(await names(), ["Changed", "Second"]);
    if (open === phone) await press("Escape");

    await act("Rename view");
    await nameField().fill("First");
    await press("Enter");
    await focusIs("First");
  }
});

test("on a phone the search stays in place as tags are chosen, and only the dialog of a new view says what a view is", async () => {
  fill([[2, "steady calm"]]);
  await make(["Steady", "steady"]);
  await phone();
  await page.goto(site);
  await heading("All notes").waitFor();
  const search = page.locator("main header").getByRole("button", { name: "Search" });
  const before = await boxOf(search);
  const told = page.getByRole("dialog").getByText("A view shows all notes with these tags, new ones too.");

  await button().click();
  await view("Steady").click();
  await act("Rename view");
  await nameDialog("Rename view").waitFor();
  assert.equal(await told.count(), 0);
  await press("Escape");

  await chip("calm").click();
  await saveButton().click();
  await told.waitFor();
  await press("Escape");
  assert.deepEqual(await boxOf(search), before);
});

test("a view without notes stays, and one deleted elsewhere leaves the choice", async () => {
  const ids = fill([[2, "leaving"]]);
  await make(["Leaving", "leaving"]);
  await desktop();
  await page.goto(site);
  await view("Leaving").click();
  for (const id of ids) cli(["write", id], "No tag");
  await page.getByText("New notes in this view automatically get #leaving.").waitFor();
  await heading("Leaving").waitFor();
  assert.match((await view("Leaving").textContent())!, /0 notes/);

  const [{ id }] = await (await api("GET", "")).json();
  await api("DELETE", `/${id}`);
  await heading("0 notes").waitFor();
  await chip("Remove leaving").waitFor();
});

test("the way back from a note has the name of the view it leads to", async () => {
  fill([[2, "named"]]);
  await make(["By name", "named"]);
  await phone();
  await page.goto(site);
  await button().click();
  await view("By name").click();
  await page.getByRole("link", { name: "named 1", exact: true }).click();
  await page.locator("article .note-text").waitFor();
  assert.equal(await back("By name").textContent(), "By name");
  await back("By name").click();
  await heading("By name").waitFor();
});

test("a view opens from a note, and the untagged notes are no view", async () => {
  const [id] = fill([[2, "fromnote"]]);
  create("Without a tag");
  await make(["From a note", "fromnote"]);
  await desktop();
  await read(id);
  await view("From a note").click();
  await focusIs("From a note");

  await openTag("Untagged");
  await chip("Remove Untagged").waitFor();
  assert.equal(await saveButton().count(), 0);
});

test("on a narrow phone a long name and many views do not stretch the page", async () => {
  fill([[2, "narrow"], [11, "narrow wide"]]);
  const long = "A very long name of a view that cannot fit in any row of a phone";
  await make([long, "narrow"], ...Array.from({ length: 12 }, (_, i): [string, ...string[]] => [`Saved view ${i}`, "narrow", `n${i}`]));
  await openPage({ viewport: { width: 320, height: 640 }, hasTouch: true, isMobile: true });
  await page.goto(site);
  await button().click();
  const wider = () => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  await openTag("narrow");
  await heading(long).waitFor();
  assert.equal(await wider(), 0);
  const right = (await boxOf(actions())).x + (await boxOf(actions())).width;
  assert.ok(right <= 320, `the menu button ends at ${right}`);

  await button().click();
  await view("Saved view 11").click();
  await heading("Saved view 11").waitFor();
  assert.equal(await wider(), 0);
  await chip(/^Remove n11/).click();
  await chip(/and wide,/).click();
  await saveButton().waitFor();
  assert.equal(await wider(), 0);
});
