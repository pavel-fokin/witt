/** Checks in Chrome how links are made, seen and changed, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, edit, page, press, read, select, site, text, type } from "./helpers.ts";
import { boxOf, phone } from "./list-helpers.ts";

const found = () => page.getByRole("listbox", { name: "Notes" }).getByRole("option");
const row = () => page.getByRole("group", { name: "Link" });
const dialog = () => page.getByRole("dialog", { name: "Link" });
const field = () => dialog().getByRole("combobox");

const paste = async (copied: string) => {
  await page.evaluate((copied) => navigator.clipboard.writeText(copied), copied);
  await press("ControlOrMeta+v");
};

const openDialog = async () => {
  // Only a phone has it in a menu.
  const more = page.getByRole("button", { name: "More formatting" });
  if (await more.isVisible()) await more.click();
  await page.getByRole("toolbar").getByRole("button", { name: "Link" }).click();
  await field().waitFor();
};

test("only a link to a site has an arrow, when it is read and when it is edited", async () => {
  const target = create("Without an arrow");
  const id = create(`Arrows\n\n[site](https://example.com) [note](witt://notes/${target}) [mail](mailto:a@example.com) https://example.com/bare`);
  const arrows = () => page.locator(".note-text a").evaluateAll((all) => all.map((link) => getComputedStyle(link, "::after").content !== "none"));

  await read(id);
  assert.deepEqual(await arrows(), [true, false, false, true]);
  await edit(id);
  assert.deepEqual(await arrows(), [true, false, false, true]);
});

test("a link with bold words has one arrow, at its end", async () => {
  await edit(create("Pieces\n\n[own **bold** words](https://example.com) and **[bold](https://example.com/b)**"));
  const arrows = await text().locator("a").evaluateAll((all) => all.filter((link) => getComputedStyle(link, "::after").content !== "none").map((link) => link.textContent));
  assert.deepEqual(arrows, [" words", "bold"]);
});

test("[[ finds a note by its whole id", async () => {
  const target = create("Asked by its id");
  create(`An id in the title ${target}`);
  const id = create("By id\n\nsee");
  await edit(id);

  await type(" [[");
  await paste(target);
  assert.deepEqual(await found().allInnerTexts(), ["Asked by its id", `An id in the title ${target}`]);
  await press("Enter");
  await done();
  assert.equal(contentOf(id), `By id\n\nsee [Asked by its id](witt://notes/${target})`);
});

test("[[ shows first the titles that start with the text, and all that have it", async () => {
  create("**Quokka** first");
  for (let n = 1; n <= 7; n++) create(`Number ${n} of a quokka`);
  await edit(create("Order\n\nsee"));

  await type(" [[quokka");
  await found().first().waitFor();
  const titles = await found().allInnerTexts();
  assert.equal(titles.length, 8);
  assert.deepEqual(titles.slice(0, 2), ["**Quokka** first", "Number 7 of a quokka"]);

  for (let n = 1; n <= 7; n++) await press("ArrowDown");
  const [list, last] = await Promise.all([boxOf(page.getByRole("listbox", { name: "Notes" })), boxOf(found().last())]);
  assert.ok(last.y + last.height <= list.y + list.height + 1, "the chosen note is in sight");
});

test("[[ says that no note is found, and takes no Enter", async () => {
  const id = create("None\n\nsee");
  await edit(id);

  await type(" [[nosuchnote");
  await page.getByText("No notes found").waitFor();
  await press("Enter");
  await type("next");
  assert.equal(await page.getByText("No notes found").count(), 0);
  await type(" [[nosuchnote");
  await press("Escape");
  assert.equal(await page.getByText("No notes found").count(), 0);
  assert.ok(await text().isVisible());
  await done();
  assert.equal(contentOf(id), "None\n\nsee [[nosuchnote\n\nnext [[nosuchnote");
});

test("an address pasted over words makes a link of them, in one undo step", async () => {
  const target = create("Pasted over");
  const id = create("Over\n\none two three four");
  await edit(id);

  for (const [words, copied] of [
    ["one", "https://example.com/a_b"],
    ["two", `witt://notes/${target}`],
    ["three", `${site}/notes/${target}`],
    ["four", `[Pasted over](witt://notes/${target})`],
  ]) {
    await select(words);
    await paste(copied);
  }
  await press("ControlOrMeta+z");
  await done();
  assert.equal(contentOf(id), `Over\n\n[one](https://example.com/a_b) [two](witt://notes/${target}) [three](witt://notes/${target}) four`);
});

test("an address takes the place of another one, and of code nothing but text", async () => {
  const id = create("Places\n\nold `code`\n\n```\nblock\n```");
  await edit(id);

  await select("block");
  await paste("https://example.com/block");
  await select("old");
  await paste("https://example.com/old");
  await done();
  assert.equal(contentOf(id), "Places\n\n[old](https://example.com/old) `code`\n\n```\nhttps://example.com/block\n```");

  const other = create("Address\n\nhttps://example.com/old");
  await edit(other);
  await select("https://example.com/old");
  await paste("https://example.com/new");
  await done();
  assert.match(contentOf(other), /^Address\n\n<?https:\/\/example.com\/new>?$/);
});

test("the address of a note pasted between words is a link with its title", async () => {
  const target = create("Has [one] title");
  const id = create("Between\n\nsee");
  await edit(id);

  await type(" ");
  await paste(`${site}/notes/${target}`);
  await type(" and [[");
  await paste(`witt://notes/${target}`);
  await type(" but witt://notes/zzzzzz");
  await done();
  const link = `[Has [one] title](witt://notes/${target})`;
  assert.equal(contentOf(id).replaceAll("\\", ""), `Between\n\nsee ${link} and ${link} but witt://notes/zzzzzz`);
});

test("a copied link is pasted into another note as a link", async () => {
  const target = create("Copied ] with a bracket");
  await read(target);
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Copy link" }).click();
  await page.getByText("Link copied").waitFor();
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), `[Copied \\] with a bracket](witt://notes/${target})`);

  await edit(create("Gets it\n\nsee"));
  await type(" ");
  await press("ControlOrMeta+v");
  assert.equal(await text().locator("a").innerText(), "Copied ] with a bracket");
});

test("the dialog makes a link of the selected words, or with the title of the note", async () => {
  const target = create("Chosen in the dialog");
  const id = create("Dialog\n\nsome words here");
  await edit(id);

  await select("words");
  await openDialog();
  await type("chosen in");
  assert.deepEqual(await dialog().getByRole("option").allInnerTexts(), ["Chosen in the dialog"]);
  await press("Enter");
  await dialog().waitFor({ state: "detached" });
  await type(", typed on, ");
  await openDialog();
  await type(target);
  await dialog().getByRole("option").click();
  await type(".");
  await done();
  assert.equal(contentOf(id), `Dialog\n\nsome [words](witt://notes/${target}), typed on, [Chosen in the dialog](witt://notes/${target}). here`);
});

test("the dialog takes an address, also without its https", async () => {
  const id = create("Addresses\n\none two");
  await edit(id);

  for (const [words, typed, label] of [
    ["one", "https://example.com/one", "Link to example.com/one"],
    ["two", "example.com/two", "Link to example.com/two"],
  ]) {
    await select(words);
    await openDialog();
    await type(typed);
    assert.deepEqual(await dialog().getByRole("option").allInnerTexts(), [label]);
    await press("Enter");
  }
  await openDialog();
  await type("nosuchnote");
  await dialog().getByText("No notes found").waitFor();
  await press("Enter");
  // Escape closes only the dialog.
  await press("Escape");
  await dialog().waitFor({ state: "detached" });
  assert.ok(await text().evaluate((element) => element === document.activeElement));
  await done();
  assert.equal(contentOf(id), "Addresses\n\n[one](https://example.com/one) [two](https://example.com/two)");
});

test("a pressed link says where it leads until something is typed", async () => {
  const target = create("Where it leads");
  const id = create(`Row\n\n[a note](witt://notes/${target}) and [a site](https://example.com/page) and [gone](witt://notes/zzzzzz) end`);
  await edit(id);
  assert.equal(await row().count(), 0);

  await text().locator("a", { hasText: "a note" }).click();
  const open = row().getByRole("link", { name: "Open Where it leads" });
  assert.deepEqual([await open.getAttribute("href"), await open.getAttribute("target")], [`/notes/${target}`, "_blank"]);
  await text().locator("a", { hasText: "a site" }).click();
  assert.equal(await row().getByRole("link").getAttribute("href"), "https://example.com/page");
  await text().locator("a", { hasText: "gone" }).click();
  await row().getByText("Note not found").waitFor();
  assert.equal(await row().getByRole("link").count(), 0);

  await press("Escape");
  assert.equal(await row().count(), 0);
  assert.ok(await text().isVisible());
  await text().locator("a", { hasText: "gone" }).click();
  await row().waitFor();
  await type("x");
  assert.equal(await row().count(), 0);
});

test("a link is changed and taken off, and its words stay", async () => {
  const [first, second] = [create("First target"), create("Second target")];
  const id = create(`Change\n\n[own **words**](witt://notes/${first}) and [First target](witt://notes/${first}) and [site](https://example.com) and https://example.com/bare`);
  await edit(id);

  for (const words of ["own", "First target"]) {
    await text().locator("a", { hasText: words }).click();
    await row().getByRole("button", { name: "Change link" }).click();
    assert.equal(await field().inputValue(), "First target");
    await type("second target");
    await press("Enter");
    await dialog().waitFor({ state: "detached" });
  }
  await text().locator("a", { hasText: "site" }).click();
  await row().getByRole("button", { name: "Remove" }).click();
  assert.equal(await row().count(), 0);

  // An address in the text is a link by itself.
  await text().locator("a", { hasText: "bare" }).click();
  await row().waitFor();
  assert.equal(await row().getByRole("button", { name: "Remove" }).count(), 0);
  await done();
  assert.equal(
    contentOf(id),
    `Change\n\n[own **words**](witt://notes/${second}) and [Second target](witt://notes/${second}) and site and <https://example.com/bare>`,
  );
});

test("Enter in the dialog of a link leaves it as it is", async () => {
  const target = create("Same start");
  const id = create(`Kept\n\n[Same start](witt://notes/${target}) here`);
  create("Same start");
  create("Same start and more");
  await edit(id);

  await text().locator("a").click();
  await row().getByRole("button", { name: "Change link" }).click();
  assert.deepEqual(await dialog().getByRole("option").allInnerTexts(), ["Same start", "Same start", "Same start and more"]);
  await press("Enter");
  await dialog().waitFor({ state: "detached" });
  await done();
  assert.equal(contentOf(id), `Kept\n\n[Same start](witt://notes/${target}) here`);
});

test("the dialog offers a site and a mail address after the notes that have it", async () => {
  create("Notes on example.org hosting");
  await edit(create("Sites\n\nwords"));
  await openDialog();

  for (const [typed, offered] of [
    ["example.org", ["Notes on example.org hosting", "Link to example.org"]],
    ["example.org:8080/x", ["Link to example.org:8080/x"]],
    ["a@example.org", ["Link to a@example.org"]],
  ] as const) {
    await field().fill(typed);
    assert.deepEqual(await dialog().getByRole("option").allInnerTexts(), offered);
  }
});

test("words that name an address follow it, and can be left without the link", async () => {
  const id = create("Names\n\nhttps://example.com/old and [example.com](https://example.com)");
  await edit(id);

  await select("example.com/old");
  await paste("https://new.org/page");
  await text().locator("a", { hasText: /^example.com$/ }).click();
  await row().getByRole("button", { name: "Remove" }).click();
  await done();
  assert.match(contentOf(id), /^Names\n\n<?https:\/\/new.org\/page>? and example.com$/);
});

test("the row is of the pressed link, and Escape on its buttons closes only it", async () => {
  await edit(create("Two\n\n[aaa](https://a.example)[bbb](https://b.example) end"));
  const { width, height } = await boxOf(text().locator("a").first());

  await text().locator("a").first().click({ position: { x: width - 14, y: height / 2 } });
  await row().getByRole("link", { name: "Open a.example" }).waitFor();
  await row().getByRole("button", { name: "Change link" }).focus();
  await press("Escape");
  assert.equal(await row().count(), 0);
  assert.ok(await text().evaluate((element) => element === document.activeElement));
});

test("on a phone a link is made and changed without ending the edit", async () => {
  await phone();
  const target = create("Reached on a phone");
  const id = create("Phone\n\nsome words");
  await edit(id);

  await select("words");
  await openDialog();
  await type("reached");
  await dialog().getByRole("option").tap();
  await dialog().waitFor({ state: "detached" });
  await text().locator("a").tap();
  await row().waitFor();
  // Longer than the text needs to be without the focus to be finished.
  await page.waitForTimeout(200);
  assert.ok(await text().isVisible());

  const box = await boxOf(row());
  assert.ok(box.x >= 0 && box.x + box.width <= 390);
  await row().getByRole("button", { name: "Change link" }).tap();
  await dialog().getByRole("button", { name: "Cancel" }).tap();
  await dialog().waitFor({ state: "detached" });
  await page.waitForTimeout(200);
  assert.ok(await text().isVisible());
  await done();
  assert.equal(contentOf(id), `Phone\n\nsome [words](witt://notes/${target})`);
  assert.equal(cli(["history", id]).split("\n").length, 2);
});
