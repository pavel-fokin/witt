/** Checks in Chrome that the person archives notes and finds them again, as a person sees it. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, edit, openPage, page, read, site, type } from "./helpers.ts";
import { desktop, phone } from "./list-helpers.ts";

const action = async (name: string) => {
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("group", { name: "Note actions" }).getByRole("button", { name, exact: true }).click();
};
const mark = () => page.getByRole("main").getByText("Archived", { exact: true });
const inMain = (name: string) => page.getByRole("main").getByRole("link", { name });

const archived = async (content: string) => {
  const id = create(content);
  await read(id);
  await action("Archive");
  await mark().waitFor();
  return id;
};

test("an archived note leaves the list and the tags, and is in the archive", async () => {
  await desktop();
  const id = await archived("Put away\n\n#lonelytag");
  await page.getByText("Note archived").first().waitFor();
  assert.equal(page.url(), `${site}/notes/${id}`);

  await page.goto(site);
  await page.getByRole("button", { name: /^All notes/ }).waitFor();
  assert.equal(await inMain("Put away").count(), 0);
  assert.equal(await page.getByRole("button", { name: /lonelytag/ }).count(), 0);

  await page.getByRole("link", { name: /^Archive/ }).click();
  await page.getByRole("heading", { name: "Archive", exact: true }).waitFor();
  // Nothing of the list is chosen there.
  assert.equal(await page.getByRole("navigation", { name: "Places and tags" }).locator("[aria-current=true]").count(), 0);
  await inMain("Put away").click();
  await mark().waitFor();
  await page.getByRole("link", { name: "Back to archive" }).click();
  await inMain("Put away").click();

  await page.getByRole("button", { name: "Unarchive" }).click();
  await mark().waitFor({ state: "detached" });
  await page.goto(site);
  await inMain("Put away").waitFor();
});

test("an archived note is edited where it is, on a phone too", async () => {
  await phone();
  const id = await archived("Edited away\n\ntext");
  await edit(id);
  await mark().waitFor();
  await type(" more");
  await done();
  await mark().waitFor();
  assert.match(cli(["read", id]), /archived: true[^]*text more/);

  await edit(id);
  await type(" words");
  await page.getByRole("button", { name: "Unarchive" }).click();
  await mark().waitFor({ state: "detached" });
  // The edit goes on.
  await type(" here");
  await done();
  assert.equal(contentOf(id), "Edited away\n\ntext more words here");
});

for (const how of ["mouse", "keyboard"]) {
  test(`unarchived with the ${how}, a note is still being edited`, async () => {
    await desktop();
    const id = await archived("On a desk\n\ntext");
    await edit(id);
    await type(" more");
    const unarchive = page.getByRole("button", { name: "Unarchive" });
    if (how === "mouse") await unarchive.click();
    else {
      await unarchive.focus();
      await page.keyboard.press("Enter");
    }
    await mark().waitFor({ state: "detached" });
    await type(" words");
    await done();
    assert.equal(contentOf(id), "On a desk\n\ntext more words");
  });
}

test("words find an archived note, after the others and with its mark", async () => {
  await archived("Zebrafish first");
  create("Other\n\nabout a zebrafish");
  await page.goto(site);
  await inMain("Other").waitFor();
  await page.keyboard.press("ControlOrMeta+k");
  const options = page.getByRole("listbox", { name: "Notes" }).getByRole("option");
  await options.first().waitFor();
  assert.equal(await options.filter({ hasText: "Zebrafish first" }).count(), 0);

  await type("zebrafish");
  await options.filter({ hasText: "Zebrafish first" }).waitFor();
  const found = await options.allInnerTexts();
  assert.equal(found.length, 2);
  assert.match(found[0], /^Other/);
  assert.doesNotMatch(found[0], /Archived/);
  assert.match(found[1], /^Zebrafish first[^]*Archived/);
});

test("links with an archived note go on working", async () => {
  const linked = create("Linked to");
  const id = await archived(`Leads on\n\n[there](witt://notes/${linked})`);
  const from = create(`Leads away\n\n[words](witt://notes/${id})`);

  await read(id);
  await page.getByRole("link", { name: "there" }).click();
  await page.getByRole("link", { name: "Back to Leads on" }).waitFor();

  await edit(from);
  await page.locator("[contenteditable=true] a").click();
  await page.getByRole("link", { name: "Open Leads on" }).waitFor();
  await page.getByRole("button", { name: "Change link" }).click();
  assert.equal(await page.getByRole("dialog", { name: "Link" }).getByRole("combobox").inputValue(), "Leads on");
  await page.keyboard.press("Enter");
  await done();
  assert.equal(contentOf(from), `Leads away\n\n[words](witt://notes/${id})`);

  // Only what is in use is offered for a new link.
  await edit(from);
  await type(" [[Leads");
  await page.getByText("No notes found").waitFor();
});

test("a note deleted from the archive goes back there, and the trash says so", async () => {
  await archived("Away and gone");
  await action("Delete");
  await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click();
  await page.waitForURL(`${site}/`);
  await page.goto(`${site}/trash`);
  const row = page.getByRole("main").getByRole("listitem").filter({ hasText: "Away and gone" });
  await row.getByText("Archived", { exact: true }).waitFor();
  await row.getByRole("button", { name: "Restore" }).click();
  await row.waitFor({ state: "detached" });
  await page.goto(`${site}/archive`);
  await inMain("Away and gone").waitFor();
});

test("an archive that fails says so", async () => {
  const id = create("Stays here");
  await openPage({});
  await read(id);
  await page.route("**/archive", (route) => route.abort());
  await action("Archive");
  await page.getByText("Cannot reach the server. The note was not archived.").first().waitFor();
  assert.equal(await mark().count(), 0);
});
