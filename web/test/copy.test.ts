/** Checks what the menu of a note copies. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { create, page, read } from "./helpers.ts";

async function copied(item: "Copy text" | "Copy as Markdown", notice: string) {
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: item }).click();
  await page.getByText(notice).waitFor();
  return page.evaluate(() => navigator.clipboard.readText());
}

async function textOf(content: string) {
  await read(create(content));
  return copied("Copy text", "Text copied");
}

test("Copy as Markdown gives the note as written, and Copy text without the markup", async () => {
  const content = "# Title\n\nSome **bold**, *soft* and `code` with \\*stars\\*\nin one paragraph\n\n#idea #witt";
  await read(create(content));
  assert.equal(await copied("Copy as Markdown", "Markdown copied"), content);
  assert.equal(await copied("Copy text", "Text copied"), "Title\n\nSome bold, soft and code with *stars*\nin one paragraph");
});

test("links keep their addresses in the text, but not those to notes", async () => {
  const target = create("Target");
  const lines = [
    ["[docs](https://example.com/a)", "docs (https://example.com/a)"],
    ["[by name][ref]", "by name (https://example.com/ref)"],
    ["https://example.com/b", "https://example.com/b"],
    ["[example.com](https://example.com)", "https://example.com"],
    ["www.example.com and me@example.com", "www.example.com and me@example.com"],
    [`[the plan](witt://notes/${target})`, "the plan"],
    ["![Map](https://example.com/map.png)", "Map (https://example.com/map.png)"],
    ["![](https://example.com/map.png)", "https://example.com/map.png"],
  ];
  const text = await textOf(`Links\n\n${lines.map(([line]) => line).join("\n\n")}\n\n[ref]: https://example.com/ref`);
  assert.equal(text, `Links\n\n${lines.map(([, line]) => line).join("\n\n")}`);
});

test("lists, quotes, code and tables stay readable in the text", async () => {
  const text = await textOf(
    "Blocks\n\n- one\n  - [x] done\n  - [ ] not yet\n- two\n\n3. three\n   - in it\n4. four\n\n> said\n>\n> twice\n\n```js\nif (a) {\n  b(); // #c\n}\n```\n\n| a | **b** |\n| - | - |\n| 1 | 2 |",
  );
  assert.equal(
    text,
    "Blocks\n\n- one\n  - [x] done\n  - [ ] not yet\n- two\n\n3. three\n   - in it\n4. four\n\n> said\n>\n> twice\n\nif (a) {\n  b(); // #c\n}\n\na\tb\n1\t2",
  );
});

test("only the lines of nothing but tags are left out of the text", async () => {
  assert.equal(
    await textOf("Tags\n\nabout #witt today\n#idea\nand on  \n#one #two  \nthe end\n\n`#code`\n\n- #item\n- last\n#under"),
    "Tags\n\nabout #witt today\nand on\nthe end\n\n#code\n\n- #item\n- last",
  );
  assert.equal(await textOf("#only #tags"), "#only #tags");
});

test("the text loses nothing to line ends, prices or a quote of tags", async () => {
  assert.equal(await textOf("Windows\r\nlines\r\n#tag\r\nend\r\n\r\n> a\r\n> b\r\n>\r\n> c"), "Windows\nlines\nend\n\n> a b\n>\n> c");
  assert.equal(await textOf("Costs $5 and $10\n\nrun `git commit\n--amend` now\n\n> #idea"), "Costs $5 and $10\n\nrun git commit --amend now");
  assert.equal(await textOf("> #idea"), "> #idea");
});

test("a to-do that was just ticked is copied ticked", async () => {
  await read(create("Ticks\n\n- [ ] buy milk"));
  await page.getByRole("checkbox").click();
  assert.equal(await copied("Copy text", "Text copied"), "Ticks\n\n- [x] buy milk");
});
