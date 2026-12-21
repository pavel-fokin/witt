/** Checks the formatting and the editing of the markdown in Chrome, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, edit, openPage, page, press, read, text, toEnd, type } from "./helpers.ts";

const menu = () => page.getByRole("group", { name: "Formatting" });
const more = () => page.getByRole("button", { name: "More formatting" }).click();
const item = (name: string) => menu().getByRole("button", { name, exact: true });
const pick = async (name: string) => {
  await more();
  await item(name).click();
};
const focused = () => text().evaluate((element) => element === document.activeElement);
const revision = (id: string) => cli(["history", id]);

/** Selects from the start of the first text to the end of the last one. */
const select = (first: string, last = first) =>
  text().evaluate(
    (box, [from, to]) => {
      const find = (words: string) => {
        const walker = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
        while (walker.nextNode()) if (walker.currentNode.textContent!.includes(words)) return walker.currentNode as Text;
        throw new Error(words);
      };
      const start = find(from);
      const end = find(to);
      getSelection()!.setBaseAndExtent(start, start.data.indexOf(from), end, end.data.indexOf(to) + to.length);
    },
    [first, last],
  );

/** Puts the caret at the end of the words. */
const after = async (words: string) => {
  await select(words);
  await press("ArrowRight");
};

test("italic is taken off a pasted heading", async () => {
  const id = create("Italic\n\n## *Pasted heading*");
  await edit(id);
  await select("Pasted heading");

  await more();
  assert.equal(await item("Italic").getAttribute("aria-pressed"), "true");
  await item("Italic").click();
  assert.equal(await menu().isVisible(), false);
  await done();
  assert.equal(contentOf(id), "Italic\n\n## Pasted heading");
});

test("the menu keeps the text focused, and Escape closes only the menu", async () => {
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

  await pick("Strikethrough");
  assert.ok(await focused());
  await done();
  assert.equal(contentOf(id), "Focus\n\n~~word~~");
});

test("strikethrough goes on and off", async () => {
  const id = create("Strike\n\nold");
  await edit(id);

  await pick("Strikethrough");
  await type(" gone");
  await more();
  assert.equal(await item("Strikethrough").getAttribute("aria-pressed"), "true");
  await item("Strikethrough").click();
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
  assert.equal(contentOf(id), "Clear\n\n## Big [link](https://example.com)\n\none two three four\n\n- [ ] task");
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
  await more();
  assert.equal(await item("To-do list").getAttribute("aria-pressed"), "true");
  await press("Escape");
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
  assert.equal(contentOf(id), "Many\n\nalpha\n\nbeta\n\ngamma\n\ndelta");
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

for (const [kind, options] of [
  ["a mouse", {}],
  ["a finger", { viewport: { width: 375, height: 640 }, hasTouch: true, isMobile: true }],
] as const) {
  test(`a press with ${kind} beside the text only closes the menu`, async () => {
    await openPage(options);
    await edit(create(`Margin with ${kind}\n\ntext`));
    await more();
    if ("hasTouch" in options) await page.touchscreen.tap(8, 500);
    else await page.mouse.click(8, 500);
    // A phone finishes a moment after the text loses the focus.
    await page.waitForTimeout(300);
    assert.equal(await menu().isVisible(), false);
    assert.ok(await focused());

    if ("hasTouch" in options) await page.touchscreen.tap(8, 500);
    else await page.mouse.click(8, 500);
    await page.locator("article .note-text").waitFor();
  });
}

const pressed = async (name: string) => {
  await more();
  const state = await item(name).getAttribute("aria-pressed");
  await press("Escape");
  return state;
};

test("a paragraph becomes a code block without its marks, in one undo step", async () => {
  const id = create("Block\n\n**see** [this](https://example.com)");
  await edit(id);
  await pick("Code block");
  assert.equal(await pressed("Code block"), "true");
  await press("ControlOrMeta+z");
  assert.equal(await pressed("Code block"), "false");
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
  assert.equal(contentOf(id), "Back\n\n\\- one\n\n&#x20; two\n\n\\# three\n\n\\<b> \\*four*");

  await edit(id);
  assert.deepEqual(await text().locator("p").allTextContents(), ["Back", "- one", "  two", "# three", "<b> *four*"]);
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

for (const width of [320, 360, 375]) {
  test(`the controls fit a phone ${width}px wide`, async () => {
    await openPage({ viewport: { width, height: 640 }, hasTouch: true, isMobile: true });
    await edit(create(`Narrow ${width}\n\ntext`));

    const controls = page.locator("header a, header [role=toolbar] button, header button[aria-label=Done]");
    const boxes = await controls.evaluateAll((all) => all.map((control) => control.getBoundingClientRect().toJSON() as DOMRect));
    assert.equal(boxes.length, 8);
    boxes.forEach((box, i) => {
      const end = i === 0 ? 0 : boxes[i - 1].right;
      assert.ok(box.left >= end && box.right <= width && box.height >= 44, JSON.stringify(boxes));
    });
    assert.ok(boxes[0].width >= 44 && boxes[7].width >= 44, JSON.stringify(boxes));
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width);

    await more();
    const box = (await menu().boundingBox())!;
    assert.ok(box.x >= 0 && box.x + box.width <= width, JSON.stringify(box));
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

test("the page scrolls and not the box, and reading goes on where it was", async () => {
  const id = create(`Long\n\n${Array.from({ length: 100 }, (_, i) => `line ${i}`).join("\n\n")}`);
  await read(id);
  await page.evaluate(() => window.scrollTo(0, 1500));
  await openSource();
  assert.equal(await page.evaluate(() => window.scrollY), 0);
  assert.ok(await source().evaluate((box) => box.scrollHeight <= box.clientHeight && box.clientHeight > innerHeight));

  await done();
  assert.ok((await page.evaluate(() => window.scrollY)) > 1000);
});
