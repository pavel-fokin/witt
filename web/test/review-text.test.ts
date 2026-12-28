/** Checks in Chrome how a review shows the old and the new text of a note together, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, page, read, site } from "./helpers.ts";
import { agent, changed, close, count, next, open, panel, paragraphs, places, position, reason } from "./review-helpers.ts";

/** A revision by the person, as the page saves one. */
const person = (id: string, edit: (content: string) => string) =>
  page
    .evaluate((id) => fetch(`/api/notes/${id}`).then((response) => response.json()), id)
    .then((note: { content: string; revision: number; hash: string }) =>
      page.evaluate(
        async ([id, body]) => {
          const response = await fetch(`/api/notes/${id}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body });
          if (!response.ok) throw new Error(await response.text());
        },
        [id, JSON.stringify({ content: edit(note.content), revision: note.revision, hash: note.hash })] as const,
      ),
    );

const clean = () => page.locator("article .note-text").innerHTML();

/** The tops of the blocks, from the top of the article, and its height. */
const layout = () =>
  page.evaluate(() => {
    const article = document.querySelector("article")!.getBoundingClientRect();
    const tops = [...document.querySelectorAll(".note-text > *, .note-text li")].map((element) => element.getBoundingClientRect().top - article.top);

    return { height: article.height, tops };
  });

/** The background of the first element with the word. */
const background = (selector: string) => page.locator(selector).first().evaluate((element) => getComputedStyle(element).backgroundColor);

test("changed words are struck through and faint, the new ones after them with a background", async () => {
  await changed("Note\n\nA snapshot of 2026-12-14, taken at noon.", "Note\n\nA snapshot of 2026-12-21, taken at noon.");
  const before = await clean();
  await open();
  assert.deepEqual(await places(), [{ old: "2026-12-14", now: "2026-12-21" }]);
  assert.equal(await page.locator("article p").nth(1).innerText(), "A snapshot of 2026-12-14 2026-12-21, taken at noon.");
  const old = await page.locator("article del").evaluate((element) => {
    const style = getComputedStyle(element);
    return { line: style.textDecorationLine, color: style.color, user: getComputedStyle(element.parentElement!).userSelect, text: getComputedStyle(element.closest("p")!).color };
  });
  assert.equal(old.line, "line-through");
  assert.notEqual(old.color, old.text);
  assert.equal(old.user, "none");
  assert.notEqual(await background("article ins"), "rgba(0, 0, 0, 0)");
  assert.equal(await background("article del"), "rgba(0, 0, 0, 0)");

  await close();
  assert.equal(await clean(), before);
});

test("links, bold, code and nested lists stay whole in the new text", async () => {
  await changed(
    "Note\n\nSee [the old guide](https://example.com/a) and **very bold words** with `code()` here.\n\n- item with a [link](https://example.com/l) inside\n  - nested item of the list\n  - another nested one",
    "Note\n\nSee [the new guide](https://example.com/a) and **very strong words** with `other()` here.\n\n- item with a [link](https://example.com/l) within\n  - nested item of the list\n  - another nested one",
  );
  const shape = () => page.locator("article .note-text").evaluate((root) => [...root.querySelectorAll("a, strong, code, ul, li")].filter((element) => !element.closest("[data-old]")).map((element) => [element.tagName, element.getAttribute("href")]));
  const before = await shape();
  const height = await clean();
  await open();
  assert.deepEqual(await shape(), before);
  assert.deepEqual(await places(), [
    { old: "old bold code()", now: "newstrongother()" },
    { old: "inside", now: "within" },
  ]);
  assert.equal(await page.locator("article a ins").first().innerText(), "new");
  assert.equal(await page.locator("article strong ins").innerText(), "strong");
  assert.equal(await page.locator("article ins > code").innerText(), "other()");
  assert.equal(await page.locator("article ul ul li").count(), 2);
  await close();
  assert.equal(await clean(), height);
});

test("a change of formatting or of an address is a change of those words", async () => {
  await changed(
    "Note\n\nmake this word strong\n\nread the [docs](https://example.com/a) today\n\nread the [guide][g] today\n\n[g]: https://example.com/old",
    "Note\n\nmake this **word** strong\n\nread the [docs](https://example.com/b) today\n\nread the [guide][g] today\n\n[g]: https://example.com/new",
  );
  assert.equal(await count(), "3 changes");
  await open();
  assert.deepEqual(await places(), [
    { old: "word", now: "word" },
    { old: "docs", now: "docs" },
    { old: "guide", now: "guide" },
  ]);
  assert.equal(await page.locator("article ins > strong").innerText(), "word");
  assert.equal(await page.getByRole("link", { name: "guide" }).getAttribute("href"), "https://example.com/new");
});

test("an old link definition does not take the place of a new one", async () => {
  await changed("Note\n\nsee [a][x] and more\n\ndrop\n\n[x]: https://example.com/old", "Note\n\nsee [a][x] and more\n\n[x]: https://example.com/new\n\nhere is [b][x]");
  await open();
  const links = await page.locator("article a:not([data-old] a)").evaluateAll((all) => all.map((link) => link.getAttribute("href")));
  assert.deepEqual(links, ["https://example.com/new", "https://example.com/new"]);
});

test("a way of writing that looks the same is not a change", async () => {
  await changed("Note\n\nan _old_ word\n\n- a c\n- b\n\n***", "Note\n\nan *old* word\n\n* a\n  c\n* b\n\n---");
  assert.equal(await count(), "");
});

test("with few words in common the whole old block is above the whole new one", async () => {
  await changed("Note\n\nThere is still a lot that is missing here.\n\nend", "Note\n\nReal time editing and attachments, only when needed.\n\nend");
  await open();
  assert.deepEqual(await places(), [{ old: "There is still a lot that is missing here.", now: "Real time editing and attachments, only when needed." }]);
  const [old, now] = [(await page.locator("article del").boundingBox())!, (await page.locator("article ins").boundingBox())!];
  assert.ok(old.y + old.height <= now.y);
});

test("blocks replaced by another number of blocks are one place, all the old above all the new", async () => {
  await changed("Note\n\nsame words one\n\nsame words two\n\nend", "Note\n\nsame words red\n\nsame words green\n\nsame words blue\n\nend");
  assert.equal(await count(), "1 change");
  await open();
  assert.deepEqual(await places(), [{ old: "same words one same words two", now: "same words redsame words greensame words blue" }]);
  assert.equal(await position(), "1 of 1, changed");
});

test("removed and added blocks and list items", async () => {
  await changed("Note\n\nfirst\n\ngone para\n\n- one\n- gone item\n- three\n\nlast", "Note\n\nfirst\n\n- one\n- three\n- added item\n\nlast\n\nnew para");
  assert.equal(await count(), "4 changes");
  await open();
  assert.deepEqual(await places(), [
    { old: "gone para", now: "" },
    { old: "gone item", now: "" },
    { old: "", now: "added item" },
    { old: "", now: "new para" },
  ]);
  assert.equal(await position(), "1 of 4, removed");
  // The items stay items of one list, and no element is where it cannot be.
  assert.equal(await page.locator("article ul").count(), 1);
  assert.equal(await page.locator("article ul > :not(li)").count(), 0);
  const tinted = await background("article [data-old] del");
  assert.notEqual(tinted, "rgba(0, 0, 0, 0)");
  await next();
  await next();
  assert.equal(await position(), "3 of 4, added");
  assert.equal(await background("article [data-old] del"), "rgba(0, 0, 0, 0)");
  assert.equal(await background("article li ins"), tinted);
  assert.equal(await page.locator("article del").first().evaluate((element) => getComputedStyle(element).textDecorationLine), "line-through");
});

test("text removed at the end, and at the start of a list, has its place", async () => {
  await changed("Note\n\n- gone\n- kept\n\nlast para", "Note\n\n- kept");
  await open();
  assert.deepEqual(await places(), [
    { old: "gone", now: "" },
    { old: "last para", now: "" },
  ]);
  assert.deepEqual(await page.locator("article .note-text").evaluate((root) => root.textContent!.match(/gone|kept|last para/g)), ["gone", "kept", "last para"]);
});

test("the numbers of an ordered list stay", async () => {
  await changed("Note\n\n1. one\n2. two\n3. three", "Note\n\n1. one\n2. three");
  await open();
  const values = await page.locator("article ol > li:not([data-old])").evaluateAll((items) => items.map((item) => (item as HTMLLIElement).value));
  assert.deepEqual(values, [1, 2]);
  assert.equal(await page.locator("article ol > li[data-old]").evaluate((item) => getComputedStyle(item).listStyleType), "none");
});

test("tables, code, formulas, raw HTML and images are always whole", async () => {
  const note = (word: string, n: number) =>
    ["Note", `| a | b |\n| - | - |\n| same | ${n} |`, `\`\`\`\nsame line\n${word}\n\`\`\``, `$$\nx = ${n}\n$$`, `<div>same ${word}</div>`, `![same](https://example.com/${word}.png)`, "end"].join("\n\n");
  await page.route("https://example.com/*.png", (route) => route.abort());
  await changed(note("old", 1), note("new", 2));
  assert.equal(await count(), "5 changes");
  const before = await clean();
  await open();
  assert.equal(await page.locator("article [data-old] [data-box]").count(), 4);
  assert.equal(await page.locator("article [data-box]:not([data-old] *)").count(), 4);
  assert.equal(await page.locator("article table").count(), 2);
  assert.equal(await page.locator("article pre").count(), 2);
  assert.equal(await page.locator("article .katex-display").count(), 2);
  assert.equal(await page.locator("article img").count(), 2);
  await close();
  assert.equal(await clean(), before);
});

test("footnotes and quotes are compared too", async () => {
  await changed("Note[^1]\n\n> a quote of the old words\n\n[^1]: the old note of it", "Note[^1]\n\n> a quote of the new words\n\n[^1]: the new note of it");
  await open();
  assert.deepEqual(await places(), [
    { old: "old", now: "new" },
    { old: "old", now: "new" },
  ]);
});

test("a footnote in old text does not renumber the others", async () => {
  await changed("Note\n\nfirst is gone[^a]\n\nkept[^b]\n\n[^a]: one\n\n[^b]: two", "Note\n\nkept[^b]\n\n[^b]: two\n\n[^a]: one");
  const numbers = () => page.locator("article [data-footnote-ref]").allInnerTexts();
  const before = await numbers();
  await open();
  assert.deepEqual(await numbers(), before);
});

test("the current change alone is tinted, and it is seen without colors too", async () => {
  await changed("Note\n\nfirst old para\n\nsecond old para", "Note\n\nfirst new para\n\nsecond new para");
  await open();
  const all = () => page.locator("article ins").evaluateAll((elements) => elements.map((element) => getComputedStyle(element).backgroundColor));
  const [first, second] = await all();
  assert.notEqual(first, second);
  await next();
  assert.deepEqual(await all(), [second, first]);

  await page.emulateMedia({ forcedColors: "active" });
  const outlines = await page.locator("article ins").evaluateAll((elements) => elements.map((element) => `${getComputedStyle(element).outlineStyle} ${getComputedStyle(element).outlineWidth}`));
  assert.deepEqual(outlines, ["solid 1px", "solid 2px"]);
});

test("a step changes no height, and the closed text is that of a clean note", async () => {
  const before = ["# Title", "intro with some words here", "- one\n- two words here\n  - nested\n- three", "```\ncode\n```", "gone", "> a quote of words", "closing words here"];
  const after = ["# Title!", "intro with other words here", "- one\n- two new words here\n  - nested\n- three", "```\ncodes\n```", "> a quote of new words", "closing words here, changed"];
  await changed(before.join("\n\n"), after.join("\n\n"));
  const plain = create(after.join("\n\n"));
  const closed = await layout();
  const html = await clean();

  await open();
  const height = await layout();
  for (let step = 0; step < 8; step++) {
    await next();
    assert.deepEqual(await layout(), height);
  }
  await close();
  assert.deepEqual(await layout(), closed);

  await read(plain);
  assert.equal(await clean(), html);
  assert.deepEqual(await layout(), closed);
});

test("a very long block is compared without a long wait", async () => {
  const words = Array.from({ length: 20_000 }, (_, index) => `w${index}`);
  await changed(`Long\n\n${words.join(" ")}`, `Long\n\n${words.join(" ").replace("w10000 ", "changed ")}`);
  const start = Date.now();
  await open();
  assert.deepEqual(await places(), [{ old: "w10000", now: "changed" }]);
  assert.ok(Date.now() - start < 5000);
});

test("a change that no word shows has the block whole", async () => {
  const image = (title: string) => `![a](https://example.com/i.png "${title}") word`;
  await page.route("https://example.com/i.png", (route) => route.abort());
  for (const [before, after] of [
    ["Pay x / y now", "Pay x/y now"],
    ["about 100 % done", "about 100% done"],
    ["one two three four", "one two\nthree four"],
    [image("first"), image("second")],
  ]) {
    await changed(`Note\n\n${before}`, `Note\n\n${after}`);
    assert.equal(await count(), "1 change", after);
    await open();
    assert.equal(await page.locator("article [data-old] del[data-place]").count(), 1, after);
    assert.equal(await page.locator("article ins[data-new]").count(), 1, after);
  }
});

test("a link written another way, and an empty item, are not changes", async () => {
  await changed("Note\n\nsee [a][x] here\n\n[x]: https://example.com/u", "Note\n\nsee [a](https://example.com/u) here");
  assert.equal(await count(), "");
  await changed("Note\n\n- one\n- two", "Note\n\n- one\n-\n- two");
  assert.equal(await count(), "");
  await changed("Note\n\n- one\n-\n- two", "Note\n\n- one\n- two");
  assert.equal(await count(), "");
});

test("a footnote defined inside a quote shows its new text", async () => {
  await changed("Note\n\n> words[^a]\n>\n> [^a]: the old note", "Note\n\n> other words[^a]\n>\n> [^a]: the new note");
  await open();
  const notes = await page.locator("article section[data-footnotes]").innerText();
  assert.match(notes, /new note/);
  assert.doesNotMatch(notes, /old note/);
  assert.equal(await page.locator("article [data-box]").count(), 0);
});

test("a character of several code points is not cut", async () => {
  await changed("done 👩‍💻 by the team in 🇫🇮 and 👍🏽 here", "done 👨‍💻 by the team in 🇫🇷 and 👍🏿 here");
  await open();
  assert.deepEqual(await places(), [{ old: "👩‍💻 🇫🇮 👍🏽", now: "👨‍💻🇫🇷👍🏿" }]);
});

// Changes made several times over.

test("a place changed several times has the old text from before, and the latest reason", async () => {
  await changed("Note\n\nfirst\n\nthe second line of it", ["Note\n\nfirst\n\nthe middle line of it", "early"], ["Note\n\nfirst\n\nthe final line of it", "late"]);
  assert.equal(await count(), "1 change");
  await open();
  assert.deepEqual(await places(), [{ old: "second", now: "final" }]);
  assert.equal(await reason(), "late");
  assert.match(await panel().innerText(), /Today, \d\d:\d\d/);
});

test("a place back to its old text, and removed text that is back, are not changes", async () => {
  await changed("Note\n\nfirst\n\nsecond\n\nthird", "Note\n\nfirst!\n\nthird", "Note\n\nfirst\n\nsecond\n\nthird");
  assert.equal(await count(), "");
});

test("removed text that the person restores is not a change", async () => {
  const id = await changed("Note\n\nfirst\n\nsecond\n\nthird", "Note\n\nfirst\n\nthird");
  await page.goto(`${site}/notes/${id}/revisions/1`);
  await page.getByRole("button", { name: "Restore this version" }).click();
  await page.locator("article .note-text").getByText("second").waitFor();
  assert.equal(await count(), "");
});

test("text added by one revision and changed by a later one is still added", async () => {
  await changed("Note\n\nfirst\n\nlast", "Note\n\nfirst\n\nnew para\n\nlast", "Note\n\nfirst\n\nnewer para\n\nlast");
  await open();
  assert.equal(await position(), "1 of 1, added");
  assert.deepEqual(await places(), [{ old: "", now: "newer para" }]);
});

test("removed text keeps its place when the block after it is changed", async () => {
  await changed("Note\n\nfirst\n\ngone\n\nsecond\n\nthird", ["Note\n\nfirst\n\nsecond\n\nthird", "cut"], ["Note\n\nfirst\n\nsecond!\n\nthird", "shout"]);
  await open();
  assert.deepEqual(await places(), [
    { old: "gone", now: "" },
    { old: "", now: "!" },
  ]);
  assert.equal(await reason(), "shout");
});

test("two removals side by side are one place", async () => {
  await changed("Note\n\none\n\ntwo\n\nend", "Note\n\none\n\nend", "Note\n\nend");
  await open();
  assert.deepEqual(await places(), [{ old: "one two", now: "" }]);
});

test("places keep their own ids when the person edits inside added text twice", async () => {
  const id = create("Top\n\nend");
  await read(id);
  await page.waitForLoadState("networkidle");
  const added = paragraphs(8, "p").join("\n\n");
  agent(id, `Top\n\n${added}\n\nend`);
  await person(id, (content) => content.replace("p 2", "mine"));
  agent(id, contentOf(id).replace("Top", "n one\n\nn two\n\nTop"));
  await person(id, (content) => content.replace("p 0", "mine too"));
  await read(id);
  await open();

  const total = Number((await position())!.match(/of (\d+)/)![1]);
  const seen: string[] = [];
  for (let step = 0; step < total; step++) {
    seen.push((await position())!.split(" ")[0]);
    await next();
  }
  assert.deepEqual(seen, Array.from({ length: total }, (_, index) => String(index + 1)));
});

test("removals that come to the same spot are one place, in their order", async () => {
  const id = create("a\n\nb\n\nCC\n\nXX\n\nDD");
  await read(id);
  await page.waitForLoadState("networkidle");
  agent(id, "a\n\nb\n\nXX");
  await person(id, (content) => content.replace("\n\nXX", ""));
  await read(id);
  await open();
  assert.deepEqual(await places(), [{ old: "CC DD", now: "" }]);
});
