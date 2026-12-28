/** Checks in Chrome the saved views: how one is made, opened, left, renamed and deleted, as a person sees them. */
import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import { cli, create, openPage, page, press, read, site, type } from "./helpers.ts";
import { back, boxOf, button, chip, desktop, dialog, fill, focusIs, heading, offered, phone, places, tag } from "./list-helpers.ts";

const saveButton = () => page.getByRole("button", { name: "Save view", exact: true });
const actions = () => page.getByRole("button", { name: "View actions" });
const nameDialog = (name: "Save view" | "Rename view" = "Save view") => page.getByRole("dialog", { name });
const nameField = () => page.getByRole("textbox", { name: "Name" });
const submit = () => page.getByRole("dialog").getByRole("button", { name: "Save", exact: true });
const inPanel = () => places().getByRole("list", { name: "Views" }).getByRole("button");
const view = (name: string) => inPanel().filter({ hasText: name });
const nested = () => page.getByRole("group", { name: /^Views in / });
const nestedView = (name: string) => nested().getByRole("button", { name: new RegExp(`^${name}\\b`) });
const names = (buttons: ReturnType<typeof inPanel>) => buttons.evaluateAll((all) => all.map((one) => one.firstChild!.textContent));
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

test("a chosen tag is saved as a view, with its name offered, and the view opens from the panel and by its tag", async () => {
  fill([[3, "skill"]]);
  await desktop();
  await page.goto(site);
  await heading("All notes").waitFor();
  assert.equal(await saveButton().count(), 0);
  assert.equal(await inPanel().count(), 0);

  await tag("skill").click();
  await saveButton().click();
  await focusIs("Name");
  assert.equal(await nameField().inputValue(), "skill");
  // What is typed takes the place of the offered name.
  await type("Навыки");
  assert.equal(await nameField().inputValue(), "Навыки");
  await press("Enter");
  await focusIs("Навыки");
  assert.deepEqual(await names(inPanel()), ["Навыки"]);
  // The view is marked, and not its tag.
  assert.deepEqual(await marked(), ["Навыки"]);
  assert.equal(await saveButton().count(), 0);

  await tag("All notes").click();
  await heading("All notes").waitFor();
  assert.equal(await actions().count(), 0);
  await tag("skill").click();
  await heading("Навыки").waitFor();
  await chip("Remove skill").click();
  await heading("All notes").waitFor();
  await view("Навыки").click();
  await heading("Навыки").waitFor();
  await chip("Remove skill").waitFor();

  await page.reload();
  await heading("Навыки").waitFor();
  assert.deepEqual(await names(inPanel()), ["Навыки"]);
  assert.deepEqual(await marked(), ["Навыки"]);
});

test("a view needs a name that no other has, and the focus goes back after Cancel and Escape", async () => {
  fill([[2, "named other"]]);
  await make(["Taken", "other"]);
  await desktop();
  await page.goto(site);
  await tag("named").click();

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
  assert.deepEqual(await names(inPanel()), ["Taken"]);
});

test("a view that cannot be saved keeps its dialog and name", async () => {
  fill([[2, "offline"]]);
  await desktop();
  await page.goto(site);
  await tag("offline").click();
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
  await tag("slow").click();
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
  await tag("quick").click();
  await saveButton().click();
  await nameField().fill("Still typed");
  answer();
  // The page behind the dialog is hidden from roles.
  await page.locator("[aria-label=Views] button", { hasText: "slow" }).waitFor();
  assert.ok(await nameDialog().isVisible());
  assert.equal(await nameField().inputValue(), "Still typed");
  await page.unroute("**/api/views");
});

test("a tag added in a view keeps the person in it, and a press on the view brings them back", async () => {
  fill([[11, "base"], [4, "base extra"]]);
  await make(["Base", "base"]);
  await desktop();
  await page.goto(site);
  await view("Base").click();
  await heading("Base").waitFor();
  await chip(/^Narrow to base and extra,/).click();
  await heading("4 notes").waitFor();
  assert.deepEqual(await marked(), ["Base", "#extra"]);
  await saveButton().waitFor();

  await view("Base").click();
  await heading("Base").waitFor();
  assert.deepEqual(await marked(), ["Base"]);
  assert.equal(await chip(/^Remove/).count(), 1);
});

test("the views inside a view stand over the list while the person is in it, and not in the panel", async () => {
  fill([[11, "outer"], [3, "outer sub"], [2, "outer sub deep"], [2, "sub"]]);
  await make(["Outer", "outer"], ["Sub too", "sub"], ["Inner", "sub", "outer"]);
  for (const open of [phone, desktop]) {
    await open();
    await page.goto(site);
    await heading("All notes").waitFor();
    assert.equal(await nested().count(), 0);
    if (open === phone) await button().click();
    assert.deepEqual(await names(inPanel()), ["Outer", "Sub too"]);
    await view("Outer").click();
    await heading("Outer").waitFor();
    assert.deepEqual(await names(nested().getByRole("button")), ["All", "Inner"]);
    assert.equal(await nestedView("All").getAttribute("aria-current"), "true");
    const before = await boxOf(nestedView("Inner"));

    await nestedView("Inner").click();
    await heading("Inner").waitFor();
    assert.equal(await nestedView("Inner").getAttribute("aria-current"), "true");
    assert.deepEqual(await boxOf(nestedView("Inner")), before);
    // The tags of the view come first among the chips.
    assert.deepEqual((await offered()).slice(0, 2), ["outer", "sub"]);
    if (open === phone) await button().click();
    // The person is still where they came in, though all tags of the other are chosen too.
    assert.deepEqual(await marked(), ["Outer"]);
    if (open === phone) await press("Escape");

    await nestedView("All").click();
    await heading("Outer").waitFor();
  }

  // One that has the focus and is deleted elsewhere gives it to the heading.
  await make(["Gone soon", "outer", "deep"]);
  await nestedView("Gone soon").focus();
  const gone = (await (await api("GET", "")).json()).find((one: { name: string }) => one.name === "Gone soon");
  await api("DELETE", `/${gone.id}`);
  await focusIs("Outer");

  // One saved in a view goes there.
  await nestedView("Inner").click();
  await chip(/and deep,/).click();
  await saveAs("Deepest");
  await focusIs("Deepest");
  assert.deepEqual(await names(nested().getByRole("button")), ["All", "Inner", "Deepest"]);
  assert.deepEqual(await names(inPanel()), ["Outer", "Sub too"]);

  // Without the outer view its views come to the panel, but for the one that is inside another.
  await nestedView("All").click();
  await act("Delete view");
  await heading("16 notes").waitFor();
  assert.deepEqual(await names(inPanel()), ["Sub too"]);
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
    // The choice stays, now without a name.
    await focusIs("2 notes");
    await chip("Remove first").waitFor();
    await saveButton().waitFor();
    assert.deepEqual((await (await api("GET", "")).json()).map((one: { name: string }) => one.name), ["Second"]);
    await page.getByRole("button", { name: "Undo" }).click();
    await focusIs("Changed");
    assert.equal(await page.getByRole("button", { name: "Undo" }).count(), 0);
    if (open === phone) await button().click();
    assert.deepEqual(await names(inPanel()), ["Changed", "Second"]);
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
  await page.getByText("No notes match").waitFor();
  await heading("Leaving").waitFor();
  assert.match((await view("Leaving").textContent())!, /0 notes/);
  assert.equal(await tag("leaving").count(), 0);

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

  await tag("Untagged").click();
  await chip("Remove Untagged").waitFor();
  assert.equal(await saveButton().count(), 0);
});

test("on a narrow phone a long name and many views do not stretch the page", async () => {
  fill([[2, "narrow"], [11, "narrow wide"]]);
  const long = "A very long name of a view that cannot fit in any row of a phone";
  await make([long, "narrow"], ...Array.from({ length: 12 }, (_, i): [string, ...string[]] => [`Nested view ${i}`, "narrow", `n${i}`]));
  await openPage({ viewport: { width: 320, height: 640 }, hasTouch: true, isMobile: true });
  await page.goto(site);
  await button().click();
  const wider = () => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  await tag("narrow").click();
  await heading(long).waitFor();
  assert.equal(await wider(), 0);
  const right = (await boxOf(actions())).x + (await boxOf(actions())).width;
  assert.ok(right <= 320, `the menu button ends at ${right}`);

  await nestedView("Nested view 11").click();
  await heading("Nested view 11").waitFor();
  assert.equal(await wider(), 0);
  await chip(/^Remove n11/).click();
  await chip(/and wide,/).click();
  await saveButton().waitFor();
  assert.equal(await wider(), 0);
});
