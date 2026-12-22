/** Checks in Chrome the counter and the review of what agents changed in a note, as a person sees them. Agents change notes by the CLI. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, done, openPage, page, press, read, site, text, type } from "./helpers.ts";

/** A revision by an agent. */
const agent = (id: string, content: string, reason = "") => cli(["write", id, ...(reason ? ["-m", reason] : [])], content);

const counter = () => page.getByRole("button", { name: /^\d+ changes?\b/ });
const panel = () => page.getByRole("complementary", { name: "Changes" });
const position = () => panel().getByRole("status").textContent();
const next = () => panel().getByRole("button", { name: "Next change" }).click();
const close = () => panel().getByRole("button", { name: "Close changes" }).click();
const reason = () => panel().locator("p").first().innerText();

/** What the counter shows once the page has settled, "" without one. */
async function count() {
  await page.waitForLoadState("networkidle");
  return (await counter().count()) ? (await counter().innerText()).replace(/, new$/, "").trim() : "";
}

const unread = async () => (await counter().getAttribute("data-unread")) !== null;

const open = async () => {
  await counter().click();
  await panel().waitFor();
};

const noAnchoring = () => page.addStyleTag({ content: "* { overflow-anchor: none !important }" });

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

const paragraphs = (length: number, word = "line") => Array.from({ length }, (_, index) => `${word} ${index}`);

/** A note that was read here, and then changed by agents. */
async function changed(before: string, ...after: (string | [string, string])[]) {
  const id = create(before);
  await read(id);
  for (const change of after) typeof change === "string" ? agent(id, change) : agent(id, ...change);
  await read(id);
  return id;
}

/** The old and the new text of each place, in the order of the text. */
const places = () =>
  page.locator("article").evaluate((article) => {
    const result: { old: string; now: string }[] = [];
    for (const element of article.querySelectorAll<HTMLElement>("ins[data-place], del[data-place], [data-box][data-place]")) {
      const place = (result[Number(element.dataset.place)] ??= { old: "", now: "" });
      const side = element.closest("[data-old]") ? "old" : "now";
      place[side] += (place[side] && element.matches("del, [data-box]") ? " " : "") + element.textContent!.trim();
    }
    return result;
  });

/** The text of the note without what a review puts into it. */
const current = () =>
  page.locator("article .note-text").evaluate((root) => {
    const copy = root.cloneNode(true) as Element;
    copy.querySelectorAll("[data-old]").forEach((element) => element.remove());
    return copy.textContent!.replace(/\s+/g, "");
  });

const clean = () => page.locator("article .note-text").innerHTML();

/** The tops of the blocks, from the top of the article, and its height. */
const layout = () =>
  page.evaluate(() => {
    const article = document.querySelector("article")!.getBoundingClientRect();
    const tops = [...document.querySelectorAll(".note-text > *, .note-text li")].map((element) => element.getBoundingClientRect().top - article.top);

    return { height: article.height, tops };
  });

/** A point on the first line of the current text that has the word, before its third letter. */
const onWord = (word: string, old = false) =>
  page.evaluate(
    ([word, old]) => {
      const walker = document.createTreeWalker(document.querySelector("article")!, NodeFilter.SHOW_TEXT);
      while (walker.nextNode()) {
        const node = walker.currentNode as Text;
        const index = node.data.indexOf(word as string);
        if (index === -1 || !!node.parentElement!.closest("[data-old]") !== old) continue;

        const range = new Range();
        range.setStart(node, index + 2);
        range.setEnd(node, index + 3);
        const { x, y, width, height } = range.getBoundingClientRect();
        return { x: x + width / 4, y: y + height / 2 };
      }
      throw new Error(`No ${word}`);
    },
    [word, old] as const,
  );

/** The background of the first element with the word. */
const background = (selector: string) => page.locator(selector).first().evaluate((element) => getComputedStyle(element).backgroundColor);

const focused = (target: ReturnType<typeof page.locator>) => target.evaluate((element) => element === document.activeElement);

// The note reads clean, and the counter.

test("a note first opened here has no changes, and later ones are counted and new, also after a reload", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph");
  await read(id);
  assert.equal(await count(), "");

  agent(id, "Note\n\nfirst paragraph\n\nsecond paragraph");
  await read(id);
  assert.equal(await count(), "1 change");
  assert.ok(await unread());
  assert.equal(await counter().getAttribute("aria-expanded"), "false");
  // The note reads clean.
  assert.equal(await page.locator("article :is(ins, del, [data-place])").count(), 0);
  assert.equal(await panel().count(), 0);

  await read(id);
  assert.equal(await count(), "1 change");
  assert.ok(await unread());

  agent(id, "Note\n\nfirst paragraph\n\nsecond paragraph\n\nthird");
  await read(id);
  assert.equal(await count(), "2 changes");
  assert.ok(await unread());
});

test("changes are viewed by the review, stay to be opened again, and a later one starts the count anew", async () => {
  const id = await changed("Note\n\none\n\ntwo\n\nthree", ["Note\n\none!\n\ntwo\n\nthree", "first"]);
  await open();
  assert.equal(await counter().getAttribute("aria-expanded"), "true");
  await close();
  assert.equal(await count(), "1 change");
  assert.equal(await unread(), false);

  await read(id);
  assert.equal(await count(), "1 change");
  assert.equal(await unread(), false);
  await open();
  assert.deepEqual(await places(), [{ old: "", now: "!" }]);
  await close();

  agent(id, "Note\n\none!\n\ntwo!\n\nthree", "second");
  await read(id);
  assert.equal(await count(), "1 change");
  assert.ok(await unread());
  await open();
  assert.equal(await reason(), "second");
  assert.match(await current(), /one!two!/);

  // Not viewed, more is added to it.
  await close();
  agent(id, "Note\n\none!\n\ntwo!\n\nthree!");
  await read(id);
  assert.equal(await count(), "1 change");
  agent(id, "Note\n\none!\n\ntwo!\n\nthree!\n\nfour");
  await read(id);
  assert.equal(await count(), "2 changes");
});

test("a note that the browser has seen starts at the revision seen last", async () => {
  const id = create("Note\n\none\n\ntwo");
  agent(id, "Note\n\none!\n\ntwo");
  agent(id, "Note\n\none!\n\ntwo!");
  await page.addInitScript((id) => localStorage.getItem("reviewed") ?? localStorage.setItem("seen", JSON.stringify({ [id]: 2 })), id);
  await read(id);
  assert.equal(await count(), "1 change");
  await open();
  assert.match(await current(), /two!/);
  assert.equal((await places()).length, 1);
});

test("the person's own edit is not a change, and an agent's after it has the person's text as the old one", async () => {
  const id = await changed("Note\n\nalpha beta gamma\n\nkeep", "Note\n\nalpha agent gamma\n\nkeep!");
  await press("e");
  await text().waitFor();
  assert.equal(await counter().count(), 0);
  await page.locator("[contenteditable] p").nth(1).click();
  await press("End");
  await type(" mine");
  await done();
  assert.equal(await count(), "1 change");
  await open();
  assert.deepEqual(await places(), [{ old: "", now: "!" }]);

  agent(id, contentOf(id).replace("mine", "theirs"));
  await read(id);
  await open();
  assert.deepEqual(await places(), [{ old: "mine", now: "theirs" }]);
});

test("the person's edit of a place takes it out of the count, also after it was viewed", async () => {
  await changed("Note\n\nfirst\n\nsecond", "Note\n\nfirst!\n\nsecond!");
  await open();
  await close();
  await press("e");
  await text().waitFor();
  await press(process.platform === "darwin" ? "Meta+ArrowDown" : "Control+End");
  await type(" and more");
  await done();
  assert.equal(await count(), "1 change");
  assert.equal(await unread(), false);
});

test("the person's edit of a list leaves the changes of its other items", async () => {
  const id = await changed("List\n\n-   one\n    -   nested\n-   two\n-   three", "List\n\n-   one!\n    -   nested\n-   two\n-   three");
  const { x, y } = await onWord("three");
  await page.mouse.dblclick(x, y);
  await text().waitFor();
  await type("X");
  await done();
  // The editor wrote the whole list its own way.
  assert.match(contentOf(id), /^- one!/m);
  assert.equal(await count(), "1 change");
});

// Old and new together.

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
  await changed("Note\n\nan _old_ word\n\n- a\n- b\n\n***", "Note\n\nan *old*\nword\n\n* a\n* b\n\n---");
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

// The panel.

test("the panel has the reason, the place and the steps, which go round", async () => {
  await changed("Note\n\none\n\ntwo\n\nthree", "Note\n\none!\n\ntwo\n\nthree", ["Note\n\none!\n\ntwo\n\nthree!", "why not"]);
  await open();
  assert.ok(await focused(panel()));
  assert.equal(await panel().evaluate((element) => getComputedStyle(element).outlineStyle), "none");
  assert.equal(await position(), "2 of 2, changed");
  assert.equal(await reason(), "why not");
  await next();
  assert.equal(await position(), "1 of 2, changed");
  assert.equal(await reason(), "No reason given");
  await panel().getByRole("button", { name: "Previous change" }).click();
  assert.equal(await position(), "2 of 2, changed");

  const box = (await panel().boundingBox())!;
  const main = (await page.locator("main").boundingBox())!;
  assert.ok(box.width <= 640);
  assert.ok(Math.abs(box.x + box.width / 2 - (main.x + main.width / 2)) < 1, JSON.stringify([box, main]));

  await close();
  await panel().waitFor({ state: "hidden" });
  assert.ok(await focused(counter()));
});

test("one change has no steps", async () => {
  await changed("Note\n\none", "Note\n\ntwo");
  await open();
  assert.equal(await panel().getByRole("button").count(), 1);
});

test("the counter closes the review too", async () => {
  await changed("Note\n\none", "Note\n\ntwo");
  await open();
  await counter().click();
  await panel().waitFor({ state: "hidden" });
  assert.equal(await counter().getAttribute("aria-expanded"), "false");
});

test("Escape closes the review and gives the focus to the counter, after what is over it", async () => {
  await page.addInitScript(() => {
    const real = window.matchMedia.bind(window);
    window.matchMedia = (query) => real(query === "(display-mode: standalone)" ? "all" : query);
  });
  await changed("Note\n\none", "Note\n\ntwo");

  await open();
  await page.getByRole("button", { name: "More actions" }).click();
  await press("Escape");
  await page.getByRole("group", { name: "Note actions" }).waitFor({ state: "hidden" });
  assert.equal(await panel().count(), 1);

  await press(process.platform === "darwin" ? "Meta+f" : "Control+f");
  await panel().focus();
  await press("Escape");
  await page.getByRole("search").waitFor({ state: "detached" });
  assert.equal(await panel().count(), 1);

  await page.getByRole("button", { name: "Search" }).first().click();
  await page.locator("dialog[open]").waitFor();
  await press("Escape");
  await page.locator("dialog[open]").waitFor({ state: "detached" }).catch(() => {});
  assert.equal(await panel().count(), 1);

  await press("Escape");
  await panel().waitFor({ state: "hidden" });
  assert.ok(await focused(counter()));
});

test("the page goes to a change that is not in sight, and the line looked at stays on open and close", async () => {
  const lines = Array.from({ length: 80 }, (_, index) => `line number ${index} of the note`);
  const after = lines.map((line, index) => (index === 2 ? "a fresh start for this one" : index === 70 ? `${line} indeed` : line));
  await changed(lines.join("\n\n"), after.join("\n\n"));
  // The browser must not be the one that holds the line.
  await noAnchoring();

  await open();
  assert.equal(await page.evaluate(() => scrollY), 0);
  await next();
  await page.waitForFunction(() => scrollY > 1000);
  await page.waitForTimeout(800);
  const box = (await page.locator("article ins").nth(1).boundingBox())!;
  assert.ok(box.y >= 60 && box.y + box.height <= (await panel().boundingBox())!.y, JSON.stringify(box));

  // A place in sight does not move the page, and the old text above comes and goes without moving the line.
  await page.evaluate(() => scrollTo(0, 900));
  const top = async () => Math.round((await page.getByText("line number 30 of").boundingBox())!.y);
  const open30 = await top();
  await close();
  assert.equal(await top(), open30);
  // Read in the same task as the press, before the page starts towards the change.
  const [was, is] = await counter().evaluate((button: HTMLElement) => {
    const line = [...document.querySelectorAll("article p")].find((p) => p.textContent!.startsWith("line number 30 of"))!;
    const was = line.getBoundingClientRect().top;
    button.click();
    return [was, line.getBoundingClientRect().top];
  });
  assert.equal(Math.round(is), Math.round(was));
});

test("with reduced motion the page goes to a change at once", async () => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  const lines = Array.from({ length: 80 }, (_, index) => `line ${index}`);
  await changed(lines.join("\n\n"), lines.join("\n\n").replace("line 70", "row 70"));
  await open();
  assert.ok((await page.evaluate(() => scrollY)) > 800);
});

test("the end of the note is not covered by the panel, also with a long reason on a phone", async () => {
  await openPage({ viewport: { width: 320, height: 640 }, hasTouch: true, isMobile: true });
  const lines = Array.from({ length: 60 }, (_, index) => `line ${index}`);
  await changed(lines.join("\n\n"), [lines.join("\n\n").replace("line 0\n", "row 0\n"), "a long reason ".repeat(40)]);
  await open();
  await page.waitForTimeout(400);
  await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight));
  const last = (await page.getByText("line 59").boundingBox())!;
  const box = (await panel().boundingBox())!;
  assert.ok(box.height > 150, String(box.height));
  assert.ok(last.y + last.height <= box.y, JSON.stringify([last, box]));
});

// Editing, finding and copying.

test("a double click on the text of a review edits at that place, past old text above it", async () => {
  const before = "Press\n\ngone paragraph of words\n\nsome old words here\n\nthe second line of words";
  const after = "Press\n\nsome new words here\n\nthe second line of words";
  const id = await changed(before, after);
  await open();
  const { x, y } = await onWord("second");
  await page.mouse.dblclick(x, y);
  await text().waitFor();
  await type("X");
  await done();
  assert.equal(contentOf(id), after.replace("second", "seXcond"));
  // The review is closed on the way back.
  assert.equal(await panel().count(), 0);
});

test("a double click on old text does nothing", async () => {
  await changed("Note\n\ngone paragraph\n\nsome old words here", "Note\n\nsome new words here");
  await open();
  for (const word of ["gone", "old"]) {
    const { x, y } = await onWord(word, true);
    await page.mouse.dblclick(x, y);
  }
  await page.waitForTimeout(300);
  assert.equal(await text().count(), 0);
  assert.equal(await panel().count(), 1);
});

test("an edit from the keyboard starts at the line on screen, in a review and without", async () => {
  const lines = Array.from({ length: 60 }, (_, index) => `line ${index}`);
  await changed(lines.join("\n\n"), lines.join("\n\n").replace("line 3\n", "a wholly other thing\n"));
  await open();
  await page.evaluate(() => scrollTo(0, 900));
  const first = await page.evaluate(() => document.caretPositionFromPoint(document.querySelector("article")!.getBoundingClientRect().left + 1, 80)!.offsetNode.textContent);
  await press("e");
  await text().waitFor();
  const top = await page.evaluate(() => {
    const node = getSelection()!.focusNode!;
    return { text: node.textContent, y: node.parentElement!.getBoundingClientRect().top };
  });
  assert.equal(top.text, first);
  assert.ok(top.y > 40 && top.y < 130, JSON.stringify(top));
});

test("find and copy leave out the old text", async () => {
  await changed("Note\n\nthe old words of it\n\ngone", "Note\n\nthe new words of it");
  await open();
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
  const found = () => page.getByRole("search").getByRole("status").innerText();
  await type("old");
  assert.equal(await found(), "0 / 0");
  await page.getByRole("search").getByRole("textbox").fill("the new words");
  assert.equal(await found(), "1 / 1");
  await page.getByRole("search").getByRole("textbox").fill("gone");
  assert.equal(await found(), "0 / 0");
  await press("Escape");

  await page.locator("article p").first().evaluate((first) => {
    const range = document.createRange();
    range.setStartBefore(first);
    range.setEndAfter(first.parentElement!);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
  });
  await press(process.platform === "darwin" ? "Meta+c" : "Control+c");
  const copied = await page.evaluate(() => navigator.clipboard.readText());
  assert.match(copied, /new words/);
  assert.doesNotMatch(copied, /old|gone/);
});

test("there is no review in the editor and in the history", async () => {
  const id = await changed("Note\n\none\n\ntwo", "Note\n\none\n\ntwo!");
  await open();
  await press("e");
  await text().waitFor();
  assert.equal((await counter().count()) + (await panel().count()) + (await page.locator("[data-place]").count()), 0);
  await done();
  await counter().waitFor();
  assert.equal(await panel().count(), 0);

  await page.goto(`${site}/notes/${id}/revisions/2`);
  await page.locator("article .note-text").waitFor();
  await page.waitForLoadState("networkidle");
  assert.equal((await counter().count()) + (await page.locator("[data-place], [data-old]").count()), 0);
  assert.equal(await page.locator("article [data-change=removed]").count(), 1);
});

// What comes while the note is open.

/** As on a return to the window, without the wait for the next poll. */
const poll = () => page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));

test("a change that comes during a review joins it, the current place stays, and it is viewed", async () => {
  const id = await changed("Note\n\none\n\ntwo\n\nthree\n\nfour", ["Note\n\none\n\ntwo!\n\nthree\n\nfour", "two"], ["Note\n\none\n\ntwo!\n\nthree!\n\nfour", "three"]);
  await open();
  assert.equal(await reason(), "three");

  agent(id, "Note\n\none!\n\ntwo!\n\nthree!\n\nfour", "one");
  await poll();
  await page.waitForFunction(() => document.querySelectorAll("article ins").length === 3);
  assert.equal(await position(), "3 of 3, changed");
  assert.equal(await reason(), "three");
  assert.equal(await page.locator("article ins[data-current]").evaluate((element) => element.closest("p")!.textContent), "three!");

  await close();
  assert.equal(await unread(), false);
  await read(id);
  assert.equal(await count(), "3 changes");
  assert.equal(await unread(), false);
});

test("changes that come while the note is open are added to the count", async () => {
  const id = create("Note\n\none\n\ntwo");
  await read(id);
  await page.waitForLoadState("networkidle");
  agent(id, "Note\n\none!\n\ntwo");
  await poll();
  await counter().waitFor();
  agent(id, "Note\n\none!\n\ntwo!");
  await poll();
  await page.getByRole("button", { name: /^2 changes/ }).waitFor();
  assert.ok(await unread());
});

test("the dot of a note goes out when it is opened, and its changes stay new", async () => {
  const id = create("Dotted\n\nbody");
  const other = create("Other\n\nbody");
  await read(id);
  await read(other);

  const dot = page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"] [title="New changes"]`);
  assert.equal(await dot.count(), 0);
  agent(id, "Dotted\n\nbody changed");
  // The page asks for the notes every few seconds.
  await dot.waitFor({ timeout: 12_000 });

  await page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"]`).click();
  await page.locator("article .note-text").waitFor();
  await dot.waitFor({ state: "detached" });
  await counter().waitFor();
  assert.ok(await unread());
});

test("a change of a note never opened here gives it a dot and a count", async () => {
  const id = create("Unopened\n\nbody");
  agent(id, "Unopened\n\nbody before the list");
  const other = create("Other\n\nbody");
  const dot = page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"] [title="New changes"]`);
  await read(other);
  await page.waitForLoadState("networkidle");
  assert.equal(await dot.count(), 0);

  agent(id, "Unopened\n\nbody after the list");
  await dot.waitFor({ timeout: 12_000 });
  // It is not forgotten with the page.
  await read(other);
  await dot.waitFor();

  await page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"]`).click();
  await counter().waitFor();
  assert.equal(await count(), "1 change");
  await open();
  assert.deepEqual(await places(), [{ old: "before", now: "after" }]);
});

test("a change of the note on screen gives a new count and no dot", async () => {
  const id = create("On screen\n\nbody");
  await read(id);
  agent(id, "On screen\n\nbody changed");
  await counter().waitFor({ timeout: 12_000 });
  assert.ok(await unread());
  await page.waitForTimeout(500);
  assert.equal(await page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"] [title="New changes"]`).count(), 0);
});

test("a review starts at the latest change, and the steps go in the order of the text", async () => {
  await changed("Note\n\none\n\ntwo\n\nthree", ["Note\n\none!\n\ntwo\n\nthree", "older"], ["Note\n\none!\n\ntwo!\n\nthree!", "latest"]);
  await open();
  assert.equal(await position(), "2 of 3, changed");
  assert.equal(await reason(), "latest");
  await next();
  assert.equal(await position(), "3 of 3, changed");
  await next();
  assert.equal(await position(), "1 of 3, changed");
  assert.equal(await reason(), "older");
});

// When something goes wrong.

test("a note shows without changes if its history cannot be loaded, and gets them on a later poll", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  await read(id);
  await page.waitForLoadState("networkidle");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph");
  await page.route("**/api/notes/*/revisions", (route) => route.abort());
  await read(id);
  assert.equal(await count(), "");
  assert.match(await page.locator("article").innerText(), /second paragraph/);

  await page.unroute("**/api/notes/*/revisions");
  await counter().waitFor({ timeout: 12_000 });
  assert.ok(await unread());
});

test("a change whose text could not be loaded is still new on the next reading", async () => {
  const id = create("Note\n\none\n\ntwo");
  await read(id);
  await page.waitForLoadState("networkidle");
  agent(id, "Note\n\none\n\ntwo!");
  await page.route("**/api/notes/*/revisions/*", (route) => route.abort());
  await read(id);
  assert.equal(await count(), "");
  await page.unroute("**/api/notes/*/revisions/*");

  await read(id);
  assert.equal(await count(), "1 change");
  assert.ok(await unread());
});

test("a revision of an unknown author is not a change", async () => {
  const id = create("Note\n\none");
  await read(id);
  agent(id, "Note\n\ntwo");
  await page.route("**/api/notes/*/revisions", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: (await response.json()).map((revision: object) => ({ ...revision, source: "" })) });
  });
  await read(id);
  assert.equal(await count(), "");
});

for (const [name, script] of [
  ["blocked", () => Object.defineProperty(window, "localStorage", { get: () => { throw new DOMException("blocked"); } })],
  ["broken", () => ["seen", "reviewed"].forEach((key) => localStorage.setItem(key, "null"))],
] as const) {
  test(`${name} storage does not break the page, and the changes are counted and viewed`, async () => {
    await page.addInitScript(script);
    const id = create("Note\n\none");
    await read(id);
    await page.waitForLoadState("networkidle");
    assert.equal(await count(), "");
    agent(id, "Note\n\ntwo");
    await poll();
    await counter().waitFor({ timeout: 12_000 });
    assert.equal(await count(), "1 change");
    assert.ok(await unread());
    await open();
    assert.deepEqual(await places(), [{ old: "one", now: "two" }]);
    await close();
    assert.equal(await unread(), false);
  });
}

// On a phone.

for (const width of [320, 390]) {
  test(`a phone ${width}px wide has the counter in its header, and the panel at the bottom with large buttons that stay`, async () => {
    await openPage({ viewport: { width, height: 700 }, hasTouch: true, isMobile: true });
    const many = Array.from({ length: 12 }, (_, index) => `line ${index}`);
    const id = create(many.join("\n\n"));
    await read(id);
    await page.waitForLoadState("networkidle");
    agent(id, many.map((line) => `${line}!`).join("\n\n"), "short");
    agent(id, many.map((line, index) => `${line}${index === 1 ? "?" : "!"}`).join("\n\n"), "a reason that is long enough to wrap over several lines on a narrow screen, to be sure of it, and a longwordwithoutanyspacesinitatallwhichmustwraptooorelse");
    await read(id);
    assert.equal(await count(), "12 changes");

    const inside = async () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
    const header = await page.locator("header button, header a").evaluateAll((all) => all.map((element) => element.getBoundingClientRect()).filter(({ width }) => width > 1).map(({ left, right, height }) => ({ left, right, height })));
    assert.ok(header.every(({ left, right, height }) => left >= 0 && right <= width && height >= 44), JSON.stringify(header));
    assert.ok(await inside());

    await counter().tap();
    await panel().waitFor();
    await page.waitForTimeout(400);
    const box = (await panel().boundingBox())!;
    assert.deepEqual([box.x, box.width, Math.round(box.y + box.height)], [0, width, 700]);
    const buttons = () => panel().getByRole("button").evaluateAll((all) => all.map((button) => button.getBoundingClientRect().toJSON() as DOMRect));
    const long = await buttons();
    assert.ok(long.every(({ width, height }) => width >= 44 && height >= 44), JSON.stringify(long));
    assert.match(await reason(), /long enough/);
    assert.ok(await inside());
    await panel().getByRole("button", { name: "Next change" }).tap();
    assert.equal(await reason(), "short");
    assert.deepEqual(await buttons(), long);
  });
}

// What a review of the review found.

test("closing a review with the find bar open gives the focus to the find input", async () => {
  await changed("Note\n\none", "Note\n\ntwo");
  await open();
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
  await close();
  await panel().waitFor({ state: "hidden" });
  assert.ok(await focused(page.getByRole("search").getByRole("textbox")));
});

for (const anchoring of [true, false]) {
  test(`a change that comes above the line being read during a review does not move it${anchoring ? "" : ", without scroll anchoring"}`, async () => {
    const lines = paragraphs(80);
    const first = lines.join("\n\n").replace("line 40", "row 40");
    const id = await changed(lines.join("\n\n"), first);
    if (!anchoring) await noAnchoring();
    await open();
    await page.waitForTimeout(800);
    await page.evaluate(() => scrollTo(0, 900));
    const top = async () => Math.round((await page.getByText("line 30", { exact: true }).boundingBox())!.y);
    const before = await top();

    agent(id, first.replace("line 0", "a new start\n\nand more of it\n\nline 0").replace("line 2\n", "row 2\n"));
    await poll();
    await page.getByRole("button", { name: /^3 changes/ }).waitFor();
    assert.equal(await top(), before);
  });
}

test("a link in old text does nothing on a press", async () => {
  const before = "see [the old guide](https://example.com/a) for all\n\nkept\n\ngone [para](https://example.com/b) here\n\nend";
  await changed(before, "see [the guide](https://example.com/a) for all\n\nkept\n\nend");
  await open();
  // A block that is all old has no links to follow or to focus.
  assert.equal(await page.locator("article div[data-old] a").count(), 0);
  let opened = 0;
  page.context().on("page", () => opened++);
  await page.context().route("https://example.com/**", (route) => route.fulfill({ body: "" }));
  const url = page.url();

  const word = page.locator("article a del");
  await word.click();
  await word.click({ button: "middle" });
  await word.click({ modifiers: [process.platform === "darwin" ? "Meta" : "Control"] });
  await page.waitForTimeout(500);
  assert.equal(opened, 0);
  assert.equal(page.url(), url);
  assert.equal(await text().count(), 0);
  // The link itself still opens.
  await page.locator("article a ins, article a").first().click({ position: { x: 3, y: 5 } });
  await page.waitForTimeout(500);
  assert.equal(opened, 1);
});

test("a change at the end of a paragraph taller than the window is scrolled to", async () => {
  const words = paragraphs(1500, "w").join(" ");
  await changed(`Long\n\n${words}`, `Long\n\n${words.replace("w 1450 ", "changed ")}`);
  await open();
  await page.waitForTimeout(900);
  const box = (await page.locator("article ins").boundingBox())!;
  assert.ok(box.y >= 60 && box.y + box.height <= (await panel().boundingBox())!.y, JSON.stringify(box));
});

test("a change that no word shows has the block whole", async () => {
  const image = (title: string) => `![a](https://example.com/i.png "${title}") word`;
  await page.route("https://example.com/i.png", (route) => route.abort());
  for (const [before, after] of [
    ["Pay x / y now", "Pay x/y now"],
    ["about 100 % done", "about 100% done"],
    ["one two\\\nthree four", "one two\nthree four"],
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

test("a revision lowered by a sync does not lose the changes that come later", async () => {
  for (const [key, value] of [
    ["reviewed", { base: 9, viewed: 9 }],
    ["seen", 9],
  ] as const) {
    const id = create("Note\n\none");
    await read(id);
    await page.waitForLoadState("networkidle");
    await page.evaluate(([key, id, value]) => (localStorage.clear(), localStorage.setItem(key as string, JSON.stringify({ [id as string]: value }))), [key, id, value] as const);
    await read(id);
    await page.waitForLoadState("networkidle");
    agent(id, "Note\n\ntwo");
    await read(id);
    assert.equal(await count(), "1 change", key);
  }
});

test("find scrolls a match out from under the panel", async () => {
  const lines = paragraphs(60);
  await changed(lines.join("\n\n"), lines.join("\n\n").replace("line 0\n", "row 0\n"));
  await open();
  await page.waitForTimeout(400);
  const line = page.getByText("line 40", { exact: true });
  const end = (await panel().boundingBox())!.y;
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
  // Under the top of the panel, and well inside the window: typing in the header moves the page by up to a line and a half.
  // Only now, as a press on the header can move it too.
  await line.evaluate((element, end) => scrollBy(0, element.getBoundingClientRect().top - end + 20), end);
  await page.getByRole("search").getByRole("textbox").fill("line 40");
  const box = (await line.boundingBox())!;
  assert.ok(box.y + box.height <= (await panel().boundingBox())!.y, JSON.stringify(box));
});

test("a review opened while a newer change loads keeps what it shows", async () => {
  const id = await changed("Note\n\none\n\ntwo\n\nthree", "Note\n\none!\n\ntwo\n\nthree");
  await open();
  await close();
  agent(id, "Note\n\none!\n\ntwo!\n\nthree");
  await read(id);
  await page.waitForLoadState("networkidle");
  await open();
  await close();
  agent(id, "Note\n\none!\n\ntwo!\n\nthree!");

  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/notes/*/revisions/*", async (route) => {
    await held;
    await route.continue();
  });
  const asked = page.waitForRequest("**/api/notes/*/revisions/*");
  await poll();
  await asked;
  await open();
  assert.match(await current(), /two!three$/);
  release();
  await page.waitForFunction(() => document.querySelectorAll("article ins").length === 2);
  assert.equal(await position(), "1 of 2, changed");
  assert.match(await current(), /one!two!three!/);
});

test("a load that fails during a review leaves it, and is tried again", async () => {
  const id = await changed("Note\n\none\n\ntwo", "Note\n\none!\n\ntwo");
  await open();
  await page.route("**/api/notes/*/revisions", (route) => route.abort());
  const failed = page.waitForEvent("requestfailed", (request) => request.url().endsWith("/revisions"));
  agent(id, "Note\n\none!\n\ntwo!");
  await poll();
  await failed;
  await page.waitForTimeout(300);
  assert.equal(await panel().count(), 1);
  assert.deepEqual(await places(), [{ old: "", now: "!" }]);

  await page.unroute("**/api/notes/*/revisions");
  await page.waitForFunction(() => document.querySelectorAll("article ins").length === 2, undefined, { timeout: 12_000 });
});

test("a review that closes as no changes are left gives the focus to the actions button", async () => {
  const id = await changed("Note\n\none", "Note\n\ntwo");
  await open();
  agent(id, "Note\n\none");
  await poll();
  await panel().waitFor({ state: "hidden" });
  assert.equal(await counter().count(), 0);
  assert.ok(await focused(page.getByRole("button", { name: "More actions" })));
});

test("a footnote defined inside a quote shows its new text", async () => {
  await changed("Note\n\n> words[^a]\n>\n> [^a]: the old note", "Note\n\n> other words[^a]\n>\n> [^a]: the new note");
  await open();
  const notes = await page.locator("article section[data-footnotes]").innerText();
  assert.match(notes, /new note/);
  assert.doesNotMatch(notes, /old note/);
  assert.equal(await page.locator("article [data-box]").count(), 0);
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

test("a character of several code points is not cut", async () => {
  await changed("done 👩‍💻 by the team in 🇫🇮 and 👍🏽 here", "done 👨‍💻 by the team in 🇫🇷 and 👍🏿 here");
  await open();
  assert.deepEqual(await places(), [{ old: "👩‍💻 🇫🇮 👍🏽", now: "👨‍💻🇫🇷👍🏿" }]);
});
