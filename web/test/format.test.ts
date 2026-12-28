/** Checks the formatting and the editing of the markdown in Chrome, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, edit, openPage, page, press, read, select, site, text, toEnd, type } from "./helpers.ts";
import { back, settled, shortcut } from "./list-helpers.ts";

const phone = { viewport: { width: 375, height: 640 }, hasTouch: true, isMobile: true };
/** On a phone the menu has what the bar has no room for. */
const menu = () => page.getByRole("group", { name: "Formatting" });
const more = () => page.getByRole("button", { name: "More formatting" }).click();
const item = (name: string) => page.getByRole("toolbar").getByRole("button", { name, exact: true });
const pick = (name: string) => item(name).click();
/** Waits until the button shows that the format is on, or off. The page learns of a new selection a moment after it. */
const shows = (name: string, on: boolean) => item(name).and(page.locator(`[aria-pressed=${on}]`)).waitFor();
const focused = () => text().evaluate((element) => element === document.activeElement);
const revision = (id: string) => cli(["history", id]);

/** Puts the caret at the end of the words. */
const after = async (words: string) => {
  await select(words);
  await press("ArrowRight");
};

test("italic is taken off a pasted heading", async () => {
  const id = create("Italic\n\n## *Pasted heading*");
  await edit(id);
  await select("Pasted heading");

  await shows("Italic", true);
  await pick("Italic");
  await done();
  assert.equal(contentOf(id), "Italic\n\n## Pasted heading");
});

test("the menu of a phone keeps the text focused, and Escape closes only the menu", async () => {
  await openPage(phone);
  const id = create("Focus\n\nword");
  await edit(id);
  await select("word");

  await more();
  assert.ok(await focused());
  assert.equal(await page.evaluate(() => String(getSelection())), "word");
  await press("Escape");
  assert.equal(await menu().isVisible(), false);
  assert.ok(await text().isVisible());
  assert.ok(await focused());

  await more();
  await pick("Strikethrough");
  assert.equal(await menu().isVisible(), false);
  assert.ok(await focused());
  await more();
  await shows("Strikethrough", true);
  await press("Escape");
  await done();
  assert.equal(contentOf(id), "Focus\n\n~~word~~");
});

test("strikethrough goes on and off", async () => {
  const id = create("Strike\n\nold");
  await edit(id);

  await pick("Strikethrough");
  await type(" gone");
  await shows("Strikethrough", true);
  await pick("Strikethrough");
  await type(" kept");
  await done();
  assert.equal(contentOf(id), "Strike\n\nold ~~gone~~ kept");

  await edit(id);
  await select("gone");
  await pick("Strikethrough");
  await done();
  assert.equal(contentOf(id), "Strike\n\nold gone kept");
});

test("formatting is cleared from the selection, or from the block at the caret", async () => {
  const id = create("Clear\n\n## ***Big*** [**link**](https://example.com)\n\n**one** *two* ~~three~~ `four`\n\n- [ ] **task**");
  await edit(id);

  await select("one", "two");
  await pick("Clear formatting");
  await done();
  assert.equal(contentOf(id), "Clear\n\n## ***Big*** [**link**](https://example.com)\n\none two ~~three~~ `four`\n\n- [ ] **task**");

  await edit(id);
  for (const words of ["Big", "three", "task"]) {
    await after(words);
    await pick("Clear formatting");
  }
  await done();
  assert.equal(contentOf(id), "Clear\n\nBig [link](https://example.com)\n\none two three four\n\n- [ ] task");
});

test("clearing makes plain text of the selected headings, also in a list, in one undo step", async () => {
  const id = create("Plain\n\n# one\n\n- ## **two**\n- [ ] three\n- four\n\n  ### five\n\n## six");
  const before = revision(id);
  await edit(id);
  await select("one", "five");
  await pick("Clear formatting");
  await press("ControlOrMeta+z");
  await done();
  assert.equal(revision(id), before);

  await edit(id);
  await select("one", "five");
  await pick("Clear formatting");
  await done();
  assert.equal(contentOf(id), "Plain\n\none\n\n- two\n- [ ] three\n- four\n\n  five\n\n## six");
});

test("what is typed after clearing is plain", async () => {
  const id = create("Plain after\n\n**bold**");
  await edit(id);
  await pick("Clear formatting");
  await type(" plain");
  await done();
  assert.equal(contentOf(id), "Plain after\n\nbold plain");
});

test("a paragraph becomes a to-do and plain text again, each in one undo step", async () => {
  const id = create("Todo\n\nbuy milk");
  await edit(id);

  await pick("To-do list");
  await shows("To-do list", true);
  await done();
  assert.equal(contentOf(id), "Todo\n\n- [ ] buy milk");

  await edit(id);
  await after("buy milk");
  await pick("To-do list");
  await done();
  assert.equal(contentOf(id), "Todo\n\nbuy milk");

  await edit(id);
  await type(" now");
  await pick("To-do list");
  await press("ControlOrMeta+z");
  await done();
  assert.equal(contentOf(id), "Todo\n\nbuy milk now");
});

test("only the item at the caret becomes a to-do, in any list", async () => {
  const id = create("Nested\n\n- one\n  - two\n  - three\n\n1. first\n2. second");
  await edit(id);

  await after("two");
  await pick("To-do list");
  await after("second");
  await pick("To-do list");
  await done();
  assert.equal(contentOf(id), "Nested\n\n- one\n  - [ ] two\n  - three\n\n1. first\n2. [ ] second");
});

test("a to-do shows only its own button, and the list button makes an item of it and then plain text", async () => {
  const id = create("Item\n\n- [x] done\n- plain");
  const before = revision(id);
  await edit(id);
  await after("done");
  await shows("To-do list", true);
  await shows("List", false);

  await pick("List");
  await shows("To-do list", false);
  await shows("List", true);
  await press("ControlOrMeta+z");
  await shows("To-do list", true);
  await done();
  assert.equal(revision(id), before);

  await edit(id);
  await after("done");
  await pick("List");
  await done();
  assert.equal(contentOf(id), "Item\n\n- done\n- plain");

  await edit(id);
  await after("done");
  await pick("List");
  await done();
  assert.equal(contentOf(id), "Item\n\ndone\n\n- plain");
});

test("the list button makes items of all the to-dos in a selection, in any list", async () => {
  const id = create("Items\n\n- one\n- [ ] two\n  1. [x] three\n- [ ] four");
  await edit(id);
  await select("one", "three");
  await shows("List", false);
  await pick("List");
  await shows("List", true);
  await done();
  assert.equal(contentOf(id), "Items\n\n- one\n- two\n  1. three\n- [ ] four");
});

test("all of a selection become items of one list, and plain text again, each in one undo step", async () => {
  const id = create("Many\n\nalpha\n\n## beta\n\n- gamma\n- [x] delta\n\nomega");
  const before = revision(id);
  await edit(id);
  await select("alpha", "omega");
  await shows("List", false);
  await pick("List");
  await shows("List", true);
  await press("ControlOrMeta+z");
  await done();
  assert.equal(revision(id), before);

  await edit(id);
  await select("alpha", "omega");
  await pick("List");
  await done();
  assert.equal(contentOf(id), "Many\n\n- alpha\n- beta\n- gamma\n- delta\n- omega");

  await edit(id);
  await select("alpha", "omega");
  await pick("List");
  await done();
  assert.equal(contentOf(id), "Many\n\nalpha\nbeta\ngamma\ndelta\nomega");
});

test("taking back a list keeps what was typed before it", async () => {
  const id = create("Undo\n\nword");
  await edit(id);
  await type(" now");
  await pick("List");
  await press("ControlOrMeta+z");
  await done();
  assert.equal(contentOf(id), "Undo\n\nword now");
});

test("all of a selection become to-dos, and plain text again", async () => {
  const id = create("Many\n\nalpha\n\n## beta\n\n- gamma\n- [x] delta");
  await edit(id);

  await select("alpha", "delta");
  await pick("To-do list");
  await done();
  assert.equal(contentOf(id), "Many\n\n- [ ] alpha\n- [ ] beta\n- [ ] gamma\n- [x] delta");

  await edit(id);
  await select("alpha", "delta");
  await pick("To-do list");
  await done();
  assert.equal(contentOf(id), "Many\n\nalpha\nbeta\ngamma\ndelta");
});

test("Enter after a done task starts one that is not done, and in an empty one leaves the list", async () => {
  const id = create("Enter\n\n- [x] done");
  await edit(id);
  await after("done");
  await press("Enter");
  await type("next");
  await press("Enter");
  await press("Enter");
  await type("after");
  await done();
  assert.equal(contentOf(id), "Enter\n\n- [x] done\n- [ ] next\n\nafter");
});

test("Enter in an ordinary item makes an ordinary one", async () => {
  const id = create("Ordinary\n\n- one");
  await edit(id);
  await after("one");
  await press("Enter");
  await type("two");
  await done();
  assert.equal(contentOf(id), "Ordinary\n\n- one\n- two");
});

test("an empty to-do is saved, and code takes none", async () => {
  const id = create("Empty\n\nlast");
  await edit(id);
  await press("Enter");
  await pick("To-do list");
  await done();
  assert.match(contentOf(id), /^Empty\n\nlast\n\n- (\[ \])?$/);

  const code = create("Code\n\n```\nx = 1\n```");
  await edit(code);
  await after("x = 1");
  await pick("To-do list");
  await done();
  assert.equal(contentOf(code), "Code\n\n```\nx = 1\n```");
});

test("``` and Enter make a code block in a later paragraph of an item", async () => {
  const id = create("Rule\n\n1. Install:\n\n   text");
  await edit(id);
  await select("text");
  await type("```js");
  await press("Enter");
  await type("x");
  await done();
  assert.equal(contentOf(id), "Rule\n\n1. Install:\n\n   ```js\n   x\n   ```");
});

const table = "| a    | b    |\n| - | - |\n| **c** | **d** |";

test("a to-do goes off when the selection has a table too", async () => {
  const id = create(`With table\n\n- [ ] task\n\n${table}`);
  await edit(id);
  await select("task", "d");
  await pick("To-do list");
  await done();
  assert.equal(contentOf(id), `With table\n\ntask\n\n${table}`);
});

test("formatting is cleared from all the selected cells", async () => {
  const id = create(`Cells\n\n${table}`);
  await edit(id);
  const [from, to] = await Promise.all(["c", "d"].map(async (words) => (await text().locator("td", { hasText: words }).boundingBox())!));
  await page.mouse.move(from.x + 4, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width - 4, to.y + to.height / 2, { steps: 5 });
  await page.mouse.up();
  await text().locator(".selectedCell").nth(1).waitFor();
  await pick("Clear formatting");
  await done();
  assert.doesNotMatch(contentOf(id), /\*/);
});

test("a selection from the end of a block has nothing of it", async () => {
  const id = create("End\n\nfirst\n\nsecond");
  await edit(id);
  await after("first");
  await press("Shift+ArrowRight");
  for (let i = 0; i < "second".length; i++) await press("Shift+ArrowRight");
  await pick("To-do list");
  await done();
  assert.equal(contentOf(id), "End\n\nfirst\n\n- [ ] second");
});

// Too narrow for the wide bar, with a margin beside the column of the text.
const narrow = { viewport: { width: 760, height: 640 } };
for (const [kind, options] of [
  ["a mouse", narrow],
  ["a finger", phone],
] as const) {
  test(`a press with ${kind} beside the text only closes the menu, and the next one finishes`, async () => {
    await openPage(options);
    await edit(create(`Margin with ${kind}\n\ntext`));
    const pressMargin = () => ("hasTouch" in options ? page.touchscreen.tap(8, 500) : page.mouse.click(8, 500));
    await more();
    await pressMargin();
    // A phone finishes a moment after the text loses the focus.
    await page.waitForTimeout(300);
    assert.equal(await menu().isVisible(), false);
    assert.ok(await focused());

    await pressMargin();
    await page.locator("article .note-text").waitFor();
  });
}

for (const [kind, options] of [
  ["a mouse", {}],
  ["a finger", phone],
] as const) {
  test(`a press with ${kind} beside the buttons of the header does not finish the edit`, async () => {
    await openPage(options);
    await edit(create(`Header with ${kind}\n\ntext`));
    const header = (await page.locator("main header").boundingBox())!;
    const [x, y] = [header.x + 3, header.y + 4];
    assert.ok(await page.evaluate(([x, y]) => document.elementFromPoint(x, y)!.matches("header"), [x, y]));
    if ("hasTouch" in options) await page.touchscreen.tap(x, y);
    else await page.mouse.click(x, y);
    await page.waitForTimeout(300);
    assert.ok(await focused());
  });
}

test("a phone takes changes back one by one, and a press with nothing to take back does nothing", async () => {
  const id = create("Undo\n\ntext");
  const before = revision(id);
  await openPage(phone);
  await edit(id);
  const undo = item("Undo");
  assert.equal(await undo.getAttribute("aria-disabled"), "true");
  await undo.tap({ force: true });
  await page.waitForTimeout(300);
  assert.ok(await focused());

  await item("To-do list").tap();
  await item("Clear formatting").tap();
  assert.equal(await undo.getAttribute("aria-disabled"), "false");
  while ((await undo.getAttribute("aria-disabled")) === "false") await undo.tap();
  assert.ok(await focused());
  await done();
  assert.equal(revision(id), before);
});

test("an edit on a phone has a way back only when it cannot be saved", async () => {
  const id = create("Way back\n\ntext");
  await openPage(phone);
  await edit(id);
  assert.equal(await back().count(), 0);

  await type(" mine");
  await page.context().setOffline(true);
  await page.getByRole("button", { name: "Done" }).tap();
  await page.getByRole("alert").filter({ hasText: "Your text is kept in this browser." }).waitFor();
  // With its name, which the header of a phone leaves out.
  assert.ok((await back().locator("span").boundingBox())!.width > 1);
  await back().tap();
  await page.waitForURL(`${site}/`);

  // The text waits there.
  await page.context().setOffline(false);
  await page.goto(`${site}/notes/${id}`);
  await text().waitFor();
  await done();
  assert.equal(contentOf(id), "Way back\n\ntext mine");
});

test("a paragraph becomes a code block without its marks, in one undo step", async () => {
  const id = create("Block\n\n**see** [this](https://example.com)");
  await edit(id);
  await pick("Code block");
  await shows("Code block", true);
  await press("ControlOrMeta+z");
  await shows("Code block", false);
  await pick("Code block");
  await type("!");
  await done();
  assert.equal(contentOf(id), "Block\n\n```\nsee this!\n```");
});

test("selected blocks and items become one code block", async () => {
  const id = create("Join\n\n## head\n\n- one\n  - two\n  - three\n\n```\nfour\n```\n\nafter");
  await edit(id);
  await select("head", "four");
  await pick("Code block");
  await done();
  assert.equal(contentOf(id), "Join\n\n```\nhead\none\ntwo\nthree\nfour\n```\n\nafter");
});

test("an item leaves its list to become code, and the others stay", async () => {
  const id = create("Leave\n\n- one\n  - two\n  - three\n- four");
  await edit(id);
  await after("two");
  await pick("Code block");
  await done();
  assert.equal(contentOf(id), "Leave\n\n- one\n\n```\ntwo\n```\n\n- three\n- four");
});

for (const [name, markdown, caret, expected] of [
  ["lists after a paragraph", "text\n\n- x\n\n* y", "text", "```\ntext\n```\n\n- x\n\n* y"],
  ["a list after that of the item", "- a\n- bb\n- c\n\n* z", "bb", "- a\n\n```\nbb\n```\n\n- c\n\n* z"],
  ["a list after the items of the item", "- a\n- bb\n  - c\n\n* z", "bb", "- a\n\n```\nbb\n```\n\n- c\n\n* z"],
  ["numbered lists", "text\n\n1. x\n2. w\n\n1) y", "text", "```\ntext\n```\n\n1. x\n2. w\n\n1) y"],
]) {
  test(`a code block leaves ${name} apart`, async () => {
    const id = create(`Apart\n\n${markdown}`);
    await edit(id);
    await after(caret);
    await pick("Code block");
    await done();
    assert.equal(contentOf(id), `Apart\n\n${expected}`);
  });
}

for (const [name, markdown, first, last, expected] of [
  ["a to-do", "- # aa\n- bb", "aa", "aa", "- [ ] aa\n- bb"],
  ["to-dos", "- # aa\n- bb\n- ## cc", "aa", "cc", "- [ ] aa\n- [ ] bb\n- [ ] cc"],
]) {
  test(`items that start with a heading become ${name}, in one undo step`, async () => {
    const id = create(`Headed\n\n${markdown}`);
    const before = revision(id);
    await edit(id);
    await select(first, last);
    await pick("To-do list");
    await press("ControlOrMeta+z");
    await done();
    assert.equal(revision(id), before);

    await edit(id);
    await select(first, last);
    await pick("To-do list");
    await done();
    assert.equal(contentOf(id), `Headed\n\n${expected}`);
  });
}

for (const [what, markdown] of [
  ["a table", `before\n\n${table}\n\nlast`],
  ["an image", "before\n\n![x](https://example.com/x.png) last"],
  ["a rule", "before\n\n---\n\nlast"],
]) {
  test(`no code block is made over ${what}`, async () => {
    const content = `Keep ${what}\n\n${markdown}`;
    const id = create(content);
    const before = revision(id);
    await edit(id);
    await select("before", "last");
    await pick("Code block");
    await done();
    assert.equal(revision(id), before);
  });
}

test("code becomes plain text with its lines kept, and not markdown", async () => {
  const id = create("Back\n\n```\n- one\n  two\n\n# three\n<b> *four*\n```");
  await edit(id);
  await text().locator("pre").click();
  await pick("Code block");
  await done();
  assert.equal(contentOf(id), "Back\n\n\\- one\n&#x20; two\n\n\\# three\n\\<b> \\*four*");

  await edit(id);
  assert.deepEqual(await text().locator("p").allInnerTexts(), ["Back", "- one\n  two", "# three\n<b> *four*"]);
});

test("the other items do nothing in code", async () => {
  const id = create("Inert\n\n```\ncode\n```");
  const before = revision(id);
  await edit(id);
  await after("code");
  for (const name of ["To-do list", "Italic", "Strikethrough", "Clear formatting"]) await pick(name);
  await done();
  assert.equal(revision(id), before);
});

test("several code blocks become plain text, with the caret in the last", async () => {
  const id = create("Two\n\n```\na\n```\n\n```\nbc\n```\n\nend");
  await edit(id);
  await select("a", "bc");
  await pick("Code block");
  await type("!");
  await done();
  assert.equal(contentOf(id), "Two\n\na\n\nbc!\n\nend");
});

/** Checks that the controls of the header do not lie over each other or past its edge. Returns their boxes. */
const controlsFit = async () => {
  const controls = page.locator("main header").locator("a, button:not([popover] *)");
  const boxes = await controls.evaluateAll((all) => all.map((control) => control.getBoundingClientRect().toJSON() as DOMRect));
  const { width } = page.viewportSize()!;
  boxes.forEach((box, i) => assert.ok(box.left >= (i === 0 ? 0 : boxes[i - 1].right) && box.right <= width, JSON.stringify(boxes)));
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width);
  return boxes;
};

// The last is on its side.
for (const width of [320, 390, 844]) {
  test(`the controls fit a phone ${width}px wide`, async () => {
    await openPage({ ...phone, viewport: { width, height: 390 } });
    await edit(create(`Narrow ${width}\n\ntext`));
    const boxes = await controlsFit();
    // From md up there is a way back too.
    assert.equal(boxes.length, width < 768 ? 6 : 7);
    for (const box of boxes.slice(-6)) assert.ok(box.width >= 44 && box.height >= 44, JSON.stringify(boxes));

    await more();
    const box = (await menu().boundingBox())!;
    assert.ok(box.x >= 0 && box.x + box.width <= width, JSON.stringify(box));
    assert.ok(await menu().evaluate((menu) => [...menu.querySelectorAll("button")].every((button) => button.scrollWidth <= button.clientWidth)));
  });
}

for (const width of [768, 1024, 1280]) {
  test(`all the controls fit a window ${width}px wide, also in the Mac app`, async () => {
    await openPage({ viewport: { width, height: 640 } });
    await edit(create(`Wide ${width}\n\ntext`));
    for (const app of [false, true]) {
      await page.evaluate((app) => document.documentElement.toggleAttribute("data-app", app), app);
      for (let i = 0; i < 2; i++) {
        await settled();
        assert.ok((await controlsFit()).length >= 13);
        await shortcut();
      }
    }
  });
}

const source = () => page.getByRole("textbox", { name: "Markdown" });
const openSource = async () => {
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Edit as Markdown" }).click();
  await source().waitFor();
};
const editSource = async (id: string) => {
  await read(id);
  await openSource();
};
const unusual = "Source\n\n*   a star list\n\n\n\nSetext\n---\n\n__under__ \\* <br>   \n| a|b |\n|--|--|\n|1|2|";

test("the markdown is saved exactly as typed", async () => {
  const id = create(unusual);
  await editSource(id);
  assert.equal(await source().inputValue(), unusual);
  assert.ok(await source().evaluate((box: HTMLTextAreaElement) => box === document.activeElement && box.selectionStart === 0 && box.selectionEnd === 0));
  assert.equal(await page.getByRole("toolbar").count(), 0);

  await toEnd();
  await type("\n\n_new_ [[x");
  assert.equal(await page.getByRole("listbox").count(), 0);
  await press("Escape");
  await page.locator("article .note-text").waitFor();
  assert.equal(contentOf(id), `${unusual}\n\n_new_ [[x`);
});

test("opening and finishing the markdown makes no revision", async () => {
  const id = create(unusual);
  const before = revision(id);
  await editSource(id);
  await done();
  assert.equal(revision(id), before);
});

test("the markdown says that the note was changed meanwhile", async () => {
  const id = create("Meanwhile\n\ntext");
  await editSource(id);
  await toEnd();
  await type(" mine");
  cli(["write", id], "Meanwhile\n\ntheirs");
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByText("This note was changed while you were editing.").waitFor();
  assert.equal(await source().inputValue(), "Meanwhile\n\ntext mine");

  await page.getByRole("button", { name: "Save mine over it" }).click();
  await page.locator("article .note-text").waitFor();
  assert.equal(contentOf(id), "Meanwhile\n\ntext mine");
});

test("the page scrolls and not the box, and stays where it was from reading to editing and back", async () => {
  const id = create(`Long\n\n${Array.from({ length: 100 }, (_, i) => `line ${i}`).join("\n\n")}`);
  await read(id);
  await page.evaluate(() => window.scrollTo(0, 1500));
  await openSource();
  assert.ok((await page.evaluate(() => window.scrollY)) > 1000);
  assert.ok(await source().evaluate((box) => box.scrollHeight <= box.clientHeight && box.clientHeight > innerHeight));

  await done();
  assert.ok((await page.evaluate(() => window.scrollY)) > 1000);
});
