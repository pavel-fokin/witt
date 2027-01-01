/** Checks in Chrome the links to notes and the menu for what is typed, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, edit, page, press, read, site, text, toEnd, type } from "./helpers.ts";

// The search panel has a list of notes too.
const menu = (name: "Notes" | "Tags") => page.locator(`[role=listbox][aria-label=${name}]:not(dialog *)`);
const options = () => menu("Notes").getByRole("option");

/** A note with a link to another. */
const linked = () => {
  const target = create("Target of a link");
  return { target, id: create(`Linked\n\nsee [the target](witt://notes/${target}), then`) };
};

test("a bare # offers the most used tags and still lets a space start a heading", async () => {
  create("Topics #home #work #trip #plans #study #ideas");
  create("Another #work");
  const id = create("Tag suggestions");
  await edit(id);
  await press("Enter");
  await type("#");
  await menu("Tags").waitFor();
  assert.deepEqual(await menu("Tags").getByRole("option").allInnerTexts(), ["#work", "#home", "#ideas", "#plans", "#study"]);
  await type(" Heading");
  assert.equal(await menu("Tags").count(), 0);
  await press("Enter");
  await type("#");
  await menu("Tags").waitFor();
  await press("Enter");
  await done();
  assert.match(contentOf(id), /# Heading\s+#work$/);
});

test("a note is chosen by its title after [[", async () => {
  const target = create("# witt: состояние\n\nтекст");
  const id = create("Own title\n\nsee");
  await edit(id);

  await type(" [[");
  await menu("Notes").waitFor();
  assert.ok(!(await options().allInnerTexts()).includes("Own title"));

  await type("СОСТ");
  assert.deepEqual(await options().allInnerTexts(), ["witt: состояние"]);

  await press("Enter");
  await type(", then");
  await done();
  assert.equal(contentOf(id), `Own title\n\nsee [witt: состояние](witt://notes/${target}), then`);
});

test("a link opens the note without a reload", async () => {
  const { target, id } = linked();
  await read(id);
  await page.evaluate(() => void (document.body.dataset.same = "yes"));

  await page.locator("article a").click();
  await page.waitForURL(`${site}/notes/${target}`);
  assert.equal(await page.evaluate(() => document.body.dataset.same), "yes");
});

test("typing inside a link keeps its address", async () => {
  const { target, id } = linked();
  await edit(id);

  await text().locator("a").click();
  await type("XY");
  await done();
  assert.match(contentOf(id), new RegExp(`\\[[^\\]]*XY[^\\]]*\\]\\(witt://notes/${target}\\)`));
});

test("a text cut and pasted keeps the link", async () => {
  const { id } = linked();
  const content = contentOf(id);
  await edit(id);

  await press("ControlOrMeta+a");
  await press("ControlOrMeta+x");
  assert.equal((await text().innerText()).trim(), "");
  await press("ControlOrMeta+v");
  await done();
  assert.equal(contentOf(id), content);
});

test("a link cut and pasted alone keeps its address", async () => {
  const { target, id } = linked();
  await edit(id);

  await text().locator("a").evaluate((link) => getSelection()!.selectAllChildren(link));
  await press("ControlOrMeta+x");
  await toEnd();
  await type(" ");
  await press("ControlOrMeta+v");
  await done();
  assert.ok(contentOf(id).endsWith(`then [the target](witt://notes/${target})`), contentOf(id));
});

test("a link copied while reading keeps its address", async () => {
  const { target, id } = linked();
  const other = create("Pasted from a page\n\ntext");
  await read(id);
  await page.locator("article a").evaluate((link) => {
    const range = new Range();
    range.selectNode(link);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    document.execCommand("copy");
  });

  await edit(other);
  await type(" ");
  await press("ControlOrMeta+v");
  await done();
  assert.ok(contentOf(other).includes(`[the target](witt://notes/${target})`), contentOf(other));
});

test("a link pasted as markdown keeps its address", async () => {
  const link = `[the target](witt://notes/${create("Target of markdown")})`;
  const id = create("Pasted markdown\n\ntext");
  await edit(id);

  await type(" ");
  await page.evaluate((copied) => navigator.clipboard.writeText(copied), `${link} end`);
  await press("ControlOrMeta+v");
  await done();
  assert.ok(contentOf(id).includes(link), contentOf(id));
});

for (const { name, title, typed, shown } of [
  {
    name: "a long title is cut, without its marks",
    title: "**Meta skills** are a set of `top level` instructions #idea that guide the growth of the knowledge itself",
    typed: "meta instr",
    shown: "Meta skills are a set of top level instructions idea that…",
  },
  {
    name: "a long title without spaces keeps its start",
    title: "https://example.com/zqh/some/very/long/path/that/goes/on/and/on/for/ever",
    typed: "zqh",
    shown: "https://example.com/zqh/some/very/long/path/that/goes/on/and…",
  },
  {
    name: "only a tag loses its #, and a link in a title its address",
    title: "Fix #42 in C#7 #idea [site](https://example.com)",
    typed: "fix #42",
    shown: "Fix #42 in C#7 idea site",
  },
]) {
  test(name, async () => {
    const target = create(title);
    const id = create("Titles\n\nsee");
    await edit(id);

    await type(` [[${typed}`);
    await menu("Notes").waitFor();
    await press("Tab");
    await done();
    assert.equal(contentOf(id), `Titles\n\nsee [${shown}](witt://notes/${target})`);
  });
}

test("Escape closes the menu and not the edit", async () => {
  create("Escape target");
  const id = create("Escape\n\ntext");
  await edit(id);

  await type(" [[esc");
  await menu("Notes").waitFor();
  await press("Escape");
  assert.equal(await menu("Notes").count(), 0);
  assert.ok(await text().isVisible());

  await type("ape");
  assert.equal(await menu("Notes").count(), 0);
  await type("]] end");
  await done();
  assert.equal(contentOf(id), "Escape\n\ntext [[escape]] end");
});

test("there is no menu in code", async () => {
  create("code target");
  await edit(create("In code\n\ntext `[[c`\n\n```\n[[c\n```"));

  for (const code of ["pre code", "p code"]) {
    await text()
      .locator(code)
      .evaluate((element) => {
        // After the [[.
        getSelection()!.collapse(document.createTreeWalker(element, NodeFilter.SHOW_TEXT).nextNode(), 2);
      });
    await type("o");
    assert.equal((await text().locator(code).innerText()).trim(), "[[oc");
    assert.equal(await menu("Notes").count(), 0);
  }
});

for (const [name, lineBreak] of [
  ["soft", "\n"],
  ["hard", "\\\n"],
]) {
  test(`[[ before a ${name} line break opens no menu`, async () => {
    create("old syn");
    const id = create(`Lines\n\ntext [[old${lineBreak}sy`);
    await edit(id);

    await type("n");
    assert.equal(await menu("Notes").count(), 0);
    await done();
    assert.equal(contentOf(id), `Lines\n\ntext [[old${lineBreak}syn`);
  });
}

test("[[ before another link opens no menu", async () => {
  create("ab site sync");
  await edit(create("Over a link\n\nsee [[ab [site](https://example.com) syn"));

  await type("c");
  assert.equal(await menu("Notes").count(), 0);
});

test("[[ and a space are only brackets", async () => {
  const id = create("Brackets\n\nuse");
  await edit(id);

  await type(" [[ ");
  assert.equal(await menu("Notes").count(), 0);
  await press("Enter");
  await type("next");
  await done();
  assert.match(contentOf(id), /^Brackets\n\nuse \[\[\s+next$/);
});

test("the choice stays with its note when the list changes", async () => {
  const ids = new Map(["moving one", "moving two"].map((title) => [title, create(title)]));
  const id = create("Choice\n\nsee");
  await edit(id);
  await type(" [[moving");
  await menu("Notes").waitFor();
  await press("ArrowDown");
  const [first, chosen] = await options().allInnerTexts();
  const selected = menu("Notes").locator("[aria-selected=true]");
  assert.equal(await selected.innerText(), chosen);

  // The page asks for the notes every few seconds, and a new one comes first.
  create("moving three");
  await options().filter({ hasText: "moving three" }).waitFor();
  assert.deepEqual(await options().allInnerTexts(), ["moving three", first, chosen]);
  assert.equal(await selected.innerText(), chosen);

  await press("Enter");
  await done();
  assert.equal(contentOf(id), `Choice\n\nsee [${chosen}](witt://notes/${ids.get(chosen)})`);
});

test("a tag is completed, also after an old [[", async () => {
  create("Has a tag #zebra");
  const id = create("Tags\n\nan old [[bracket");
  await edit(id);

  await type(" #zeb");
  await menu("Tags").waitFor();
  await press("Enter");
  await done();
  assert.equal(contentOf(id), "Tags\n\nan old [[bracket #zebra");
});

test("only safe addresses and notes are links", async () => {
  const target = create("Safe target");
  const hrefs = ["https://example.com", "javascript:alert", "witt://other/x", "witt://notes/zzzzzz", `witt://notes/${target}`];
  await read(create(`Addresses\n\n${hrefs.map((href) => `[link](${href})`).join(" ")}`));

  const links = await page.locator("article a").evaluateAll((all) => all.map((link) => [link.getAttribute("href"), link.getAttribute("target")]));
  assert.deepEqual(links, [
    ["https://example.com", "_blank"],
    ["", null],
    ["", null],
    ["/notes/zzzzzz", null],
    [`/notes/${target}`, null],
  ]);
});

test("a link to a missing note says so", async () => {
  await read(create("Missing\n\n[gone](witt://notes/zzzzzz)"));
  await page.locator("article a").click();
  await page.getByText("Not found").first().waitFor();
});

test("an old version has its links", async () => {
  const { target, id } = linked();
  cli(["write", id], "Linked\n\nnothing");
  await page.goto(`${site}/notes/${id}/revisions/1`);
  await page.locator(`.note-text a[href="/notes/${target}"]`).waitFor();
});
