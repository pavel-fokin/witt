/** Checks that Enter makes a line and that the lines of a note stay as they were typed. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, edit, onWord, openPage, page, press, read, select, site, text, type } from "./helpers.ts";

/** How far each of the words is under the first one, in lines. */
const rows = (...words: string[]) =>
  page.evaluate((words) => {
    const root = document.querySelector(".ProseMirror[contenteditable=true]") ?? document.querySelector("article .note-text")!;
    const tops = words.map((word) => {
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
      while (walker.nextNode()) {
        const node = walker.currentNode as Text;
        const at = node.data.indexOf(word);
        if (at === -1) continue;
        const range = new Range();
        range.setStart(node, at);
        range.setEnd(node, at + word.length);
        return range.getBoundingClientRect().top;
      }
      throw new Error(word);
    });
    return tops.map((top) => (top - tops[0]) / 24);
  }, words);

const enter = async (times: number) => {
  for (let i = 0; i < times; i++) await press("Enter");
};
/** Puts the caret right before the word, or after it. */
const at = async (word: string, side: "before" | "after" = "before") => {
  await select(word);
  await press(side === "before" ? "ArrowLeft" : "ArrowRight");
};
const paste = async (plain: string, html?: string) => {
  await page.evaluate(
    ([plain, html]) => navigator.clipboard.write([new ClipboardItem({ "text/plain": new Blob([plain!], { type: "text/plain" }), ...(html && { "text/html": new Blob([html], { type: "text/html" }) }) })]),
    [plain, html],
  );
  await press("ControlOrMeta+v");
};

test("each Enter goes one line down, and the note looks the same when it is read and opened again", async () => {
  const id = create("one");
  await edit(id);
  await enter(1);
  await type("two");
  await enter(2);
  await type("three");
  await enter(3);
  await type("four");
  await enter(4);
  await type("five");
  const expected = [0, 1, 3, 6, 10];
  const words = ["one", "two", "three", "four", "five"];
  assert.deepEqual(await rows(...words), expected);

  await done();
  assert.equal(contentOf(id), "one\ntwo\n\nthree\n\n\nfour\n\n\n\nfive");
  assert.deepEqual(await rows(...words), expected);

  await press("e");
  await text().waitFor();
  assert.deepEqual(await rows(...words), expected);
  await at("five");
  await type("x");
  await done();
  assert.equal(contentOf(id), "one\ntwo\n\nthree\n\n\nfour\n\n\n\nxfive");
});

test("Backspace goes back a line at a time, in what was typed and in what was opened", async () => {
  const id = create("one\n\n\ntwo");
  await edit(id);
  await at("two");
  const steps = [2, 1];
  for (const step of steps) {
    await press("Backspace");
    assert.deepEqual(await rows("one", "two"), [0, step]);
  }
  await press("Backspace");
  assert.equal(await text().innerText(), "onetwo");

  await enter(3);
  assert.deepEqual(await rows("one", "two"), [0, 3]);
  for (const step of [2, 1]) {
    await press("Backspace");
    assert.deepEqual(await rows("one", "two"), [0, step]);
  }
  await done();
  assert.equal(contentOf(id), "one\ntwo");
});

test("Delete takes the lines after the caret", async () => {
  const id = create("one\n\n\ntwo");
  await edit(id);
  await at("one", "after");
  for (const step of [2, 1]) {
    await press("Delete");
    assert.deepEqual(await rows("one", "two"), [0, step]);
  }
  await press("Delete");
  await done();
  assert.equal(contentOf(id), "onetwo");
});

test("a line is written between two others, and an emptied line between two texts goes", async () => {
  const id = create("one\nthree\n\nfour");
  await edit(id);
  await at("one", "after");
  await enter(1);
  assert.deepEqual(await rows("one", "three"), [0, 2]);
  await type("two");
  await at("four");
  await enter(1);
  await press("ArrowUp");
  await press("Backspace");
  assert.deepEqual(await rows("three", "four"), [0, 2]);
  await done();
  assert.equal(contentOf(id), "one\ntwo\nthree\n\nfour");
});

test("Shift+Enter is Enter among lines, and Enter in lists, quotes and headings is as it was", async () => {
  const id = create("one\n\n- item\n\n> quote\n\n## Heading");
  await edit(id);
  await at("one", "after");
  await press("Shift+Enter");
  await type("two");
  await at("item", "after");
  await enter(1);
  await type("next");
  await at("quote", "after");
  await enter(1);
  await type("more");
  await at("Heading", "after");
  await enter(1);
  await type("text");
  await done();
  assert.equal(contentOf(id), "one\ntwo\n\n- item\n- next\n\n> quote\n>\n> more\n\n## Heading\n\ntext");
});

test("spaces at the ends of lines are not saved", async () => {
  const id = create("one");
  await edit(id);
  await type("  ");
  await enter(1);
  await type("two ");
  await enter(1);
  await type("three");
  await done();
  assert.equal(contentOf(id), "one\ntwo\nthree");
});

test("bold over a blank line stays bold on both sides, and what is typed on a new line is plain", async () => {
  const id = create("x");
  await edit(id);
  await press("Backspace");
  await press("ControlOrMeta+b");
  await type("one");
  await enter(2);
  await type("two");
  await done();
  assert.equal(contentOf(id), "**one**\n\ntwo");

  await edit(id);
  await select("two");
  await press("ControlOrMeta+b");
  await press("Home");
  await press("Backspace");
  await press("Enter");
  await done();
  assert.equal(contentOf(id), "**one**\n\n**two**");
});

for (const [name, button, line] of [["to-do", "To-do list", "- [ ] two"], ["list", "List", "- two"]] as const) {
  test(`the ${name} button takes only its line, in one undo step`, async () => {
    const id = create("one\ntwo\nthree");
    await edit(id);
    await at("two", "after");
    await format(button);
    await type("!");
    await done();
    assert.equal(contentOf(id), `one\n\n${line}!\n\nthree`);
  });
}

test("lines become to-dos and lines again", async () => {
  const id = create("top\none\n\ntwo\nthree\nend");
  await edit(id);
  await select("one", "three");
  await format("To-do list");
  assert.equal(await text().locator("li").count(), 3);
  await press("ControlOrMeta+z");
  await done();
  assert.equal(contentOf(id), "top\none\n\ntwo\nthree\nend");

  const tasks = create("- [ ] one\n- [ ] two\n- [ ] three");
  await edit(tasks);
  await select("one", "three");
  await format("To-do list");
  assert.deepEqual(await rows("one", "two", "three"), [0, 1, 2]);
  await done();
  assert.equal(contentOf(tasks), "one\ntwo\nthree");
});

for (const [typed, saved] of [["- ", "- two"], ["1. ", "1. two"], ["# ", "# two"], ["> ", "> two"], ["[ ] ", "[ ] two"]] as const) {
  test(`${typed}typed before a line changes only that line`, async () => {
    const id = create("one\ntwo\nthree");
    await edit(id);
    await at("two");
    await type(typed);
    await done();
    assert.equal(contentOf(id), typed === "[ ] " ? "one\n[ ] two\nthree" : `one\n\n${saved}\n\nthree`);
  });
}

test("- typed before the first of the lines leaves the others", async () => {
  const id = create("top\n\none\ntwo");
  await edit(id);
  await at("one");
  await type("- ");
  await done();
  assert.equal(contentOf(id), "top\n\n- one\n\ntwo");
});

test("``` and Enter on a later line start code there", async () => {
  const id = create("one");
  await edit(id);
  await enter(1);
  await type("```");
  await enter(1);
  await type("code");
  await done();
  assert.equal(contentOf(id), "one\n\n```\ncode\n```");
});

test("lines become code with their blank lines, and lines again", async () => {
  const id = create("one\ntwo\n\nthree");
  await edit(id);
  await select("one", "three");
  await format("Code block");
  await done();
  assert.equal(contentOf(id), "```\none\ntwo\n\nthree\n```");

  await edit(id);
  await at("three");
  await format("Code block");
  await done();
  assert.equal(contentOf(id), "one\ntwo\n\nthree");
});

test("a pasted text keeps its lines, plain or from a page", async () => {
  const id = create("top");
  await edit(id);
  await enter(1);
  await paste("one\ntwo\n\nthree");
  await enter(1);
  await paste("four five", "<p>four<br>five</p>");
  await done();
  assert.equal(contentOf(id), "top\none\ntwo\n\nthree\nfour\nfive");
  assert.deepEqual(await rows("top", "one", "two", "three", "four", "five"), [0, 1, 2, 4, 5, 6]);
});

test("lines are copied as lines, also for other programs, and pasted back", async () => {
  const id = create("one\ntwo\n\nthree");
  await edit(id);
  await select("one", "three");
  await press("ControlOrMeta+c");
  const [plain, html] = await page.evaluate(async () => {
    const [item] = await navigator.clipboard.read();
    return Promise.all(["text/plain", "text/html"].map(async (kind) => (await item.getType(kind)).text()));
  });
  assert.equal(plain, "one\ntwo\n\nthree");
  assert.match(html, /one<br[^>]*>two/);

  await at("three", "after");
  await enter(2);
  await press("ControlOrMeta+v");
  await done();
  assert.equal(contentOf(id), "one\ntwo\n\nthree\n\none\ntwo\n\nthree");
});

test("an edit of one line leaves all else as it was written", async () => {
  const rest = "* star\n* list\n\n\n\n__bold__ and *soft*\nsecond \\* line  \nhard break\n  \n\nnext\\\nend\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n> quote\n> goes on\n\n[link]: https://example.com\n\n\nwith [link]";
  const id = create(`Title\nfirst\n\n${rest}`);
  await edit(id);
  await at("first", "after");
  await enter(1);
  await type("added");
  await done();
  assert.equal(contentOf(id), `Title\nfirst\nadded\n\n${rest}`);
});

test("a line break is a space in a list, a quote and a table, read and edited", async () => {
  const id = create("top\n\n- item\n  goes on\n\n> quote\n> goes too");
  for (const open of [read, edit]) {
    await open(id);
    assert.equal(await page.locator("li").last().innerText(), "item goes on");
    assert.equal(await page.locator("blockquote").innerText(), "quote goes too");
  }
});

test("the caret stays at its word from reading to editing, over blank lines", async () => {
  await openPage({ viewport: { width: 800, height: 400 } });
  const id = create(`${Array.from({ length: 40 }, (_, i) => `line${i}x`).join("\n\n\n")}`);
  await read(id);
  await page.locator("article").getByText("line30x").scrollIntoViewIfNeeded();
  const { x, y } = await onWord("line30x");
  await page.mouse.dblclick(x, y);
  await text().waitFor();
  const top = await text().evaluate((box) => {
    const walker = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) if (walker.currentNode.textContent === "line30x") return walker.currentNode.parentElement!.getBoundingClientRect().top;
  });
  assert.ok(Math.abs(y - 12 - top!) < 2, `${y} ${top}`);
});

test("the history marks only the lines that changed", async () => {
  const id = create("one\ntwo\nthree");
  cli(["write", id], "one\nTWO\nthree\nfour");
  await page.goto(`${site}/notes/${id}/revisions/2`);
  await page.locator("[data-change]").first().waitFor();
  const marks = await page.locator("[data-change]").evaluateAll((all) => all.map((mark) => [mark.getAttribute("data-change"), mark.textContent]));
  assert.deepEqual(marks, [["removed", "two"], ["added", "TWO"], ["added", "four"]]);
  assert.deepEqual(await rows("one", "TWO", "three", "four"), [0, 2, 3, 4]);
});

test("code and bold over some lines are saved line by line", async () => {
  const id = create("foo\nbar\n\nend");
  await edit(id);
  await select("foo", "bar");
  await press("ControlOrMeta+e");
  await done();
  assert.equal(contentOf(id), "`foo`\n`bar`\n\nend");

  const other = create("foo\nbar\nbaz");
  await edit(other);
  await select("foo");
  // With the line break.
  await press("Shift+ArrowRight");
  await press("ControlOrMeta+b");
  await done();
  assert.equal(contentOf(other), "**foo**\nbar\nbaz");
});

test("two backticks on different lines do not make code", async () => {
  const id = create("start");
  await edit(id);
  await enter(1);
  await type("a ` key");
  await enter(1);
  await type("another ` key");
  await enter(2);
  await type("and `code` here");
  await done();
  assert.equal(contentOf(id), "start\na \\` key\nanother ` key\n\nand `code` here");
});

test("with all the text selected each line gets an item", async () => {
  const id = create("x");
  await edit(id);
  await enter(1);
  await type("one");
  await enter(2);
  await type("two");
  await press("ControlOrMeta+a");
  await format("List");
  await done();
  assert.equal(contentOf(id), "- x\n- one\n- two");
});

test("the keys for headings, code and lists act on the line of the caret", async () => {
  for (const [key, expected] of [
    ["ControlOrMeta+Alt+Digit2", "x\n\n## two\n\nthree"],
    ["ControlOrMeta+Alt+KeyC", "x\n\n```\ntwo\n```\n\nthree"],
    ["ControlOrMeta+Alt+Digit8", "x\n\n- two\n\nthree"],
    ["ControlOrMeta+Shift+KeyB", "x\n\n> two\n\nthree"],
  ]) {
    const id = create("x\ntwo\nthree");
    await edit(id);
    await at("two");
    await press(key);
    await done();
    assert.equal(contentOf(id), expected, key);
  }
});

test("only one line is joined with a heading or a list next to it", async () => {
  for (const [start, word, side, key, expected] of [
    ["# Head\n\none\ntwo\n\nthree", "one", "before", "Backspace", "# Headone\n\ntwo\n\nthree"],
    ["# Head\n\none\ntwo\n\nthree", "Head", "after", "Delete", "# Headone\n\ntwo\n\nthree"],
    ["top\n\n#\n\none\ntwo", "one", "before", "Backspace", "top\n\none\ntwo"],
    ["- item\n\none\ntwo", "one", "before", "Backspace", "- itemone\n\ntwo"],
    ["- item\n\none\ntwo", "item", "after", "Delete", "- item\n- one\n\ntwo"],
    ["---\n\none\ntwo", "one", "before", "Backspace", "---\n\none\ntwo"],
  ] as const) {
    const id = create(start);
    await edit(id);
    await at(word, side);
    await press(key);
    await done();
    assert.equal(contentOf(id), expected, `${key} at ${word} in ${start}`);
  }
});

test("Delete at the end of a heading takes one of the blank lines after it", async () => {
  const id = create("# Head\n\none\ntwo");
  await edit(id);
  await at("one");
  await enter(2);
  await at("Head", "after");
  await press("Delete");
  await done();
  assert.equal(contentOf(id), "# Head\n\n\none\ntwo");
});

test("the arrow keys go over typed blank lines one at a time", async () => {
  for (const [keys, expected] of [
    [["ArrowUp"], "top\nabc\n\n|\nxyz"],
    [["ArrowUp", "ArrowUp"], "top\nabc\n|\n\nxyz"],
    [["ArrowUp", "ArrowUp", "ArrowUp", "End"], "top\nabc|\n\n\nxyz"],
    [["ArrowUp", "ArrowUp", "ArrowUp", "ArrowDown"], "top\nabc\n|\n\nxyz"],
    [["ArrowUp", "ArrowUp", "ArrowUp", "ArrowDown", "ArrowDown", "ArrowDown", "End"], "top\nabc\n\n\nxyz|"],
    [["ArrowUp", "ArrowUp", "ArrowUp", "End", "ArrowRight", "ArrowRight"], "top\nabc\n\n|\nxyz"],
    [["ArrowLeft", "ArrowLeft", "ArrowLeft", "ArrowLeft", "ArrowLeft"], "top\nabc\n|\n\nxyz"],
  ] as const) {
    const id = create("top\nabc");
    await edit(id);
    await enter(3);
    await type("xyz");
    for (const key of keys) await press(key);
    await type("|");
    await done();
    assert.equal(contentOf(id), expected, keys.join());
  }
});

test("a button does nothing while the text is saved", async () => {
  const id = create("one\ntwo\nthree");
  await edit(id);
  await at("two");
  await format("List");
  await page.route("**/*", async (route) => {
    if (route.request().method() !== "GET") await new Promise((resolve) => setTimeout(resolve, 500));
    await route.continue();
  });
  await page.getByRole("button", { name: "Done" }).click();
  await format("List");
  await page.locator("article li").waitFor();
  assert.equal(contentOf(id), "one\n\n- two\n\nthree");
});

test("a second press of a button puts the line back among the others", async () => {
  for (const name of ["List", "To-do list", "Code block", "Heading"]) {
    const id = create("one\ntwo\nthree");
    await edit(id);
    await at("two");
    await type("x");
    await format(name);
    await format(name);
    await done();
    assert.equal(contentOf(id), "one\nxtwo\nthree", name);
  }
});

test("the history keeps the blank lines around what was added", async () => {
  const id = create("one\n\n\ntwo\n\nend");
  cli(["write", id], "one\n\n\nnew words\n\nend");
  await page.goto(`${site}/notes/${id}/revisions/2`);
  await page.locator("[data-change=added]").waitFor();
  const [blank, added] = await page.evaluate(() => [".blank", "[data-change=added] p"].map((which) => document.querySelector(which)!.getBoundingClientRect().top));
  assert.equal(added - blank, 24);
});

async function format(name: string) {
  const button = page.getByRole("toolbar").getByRole("button", { name, exact: true });
  if (!(await button.isVisible())) await page.getByRole("button", { name: "More formatting" }).click();
  await button.click();
}
