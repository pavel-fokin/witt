/** Checks in Chrome the markers beside what agents changed in a note, as a person sees them. Agents change notes by the CLI. */
import assert from "node:assert/strict";
import { test } from "node:test";
import type { Locator } from "playwright-core";
import { cli, contentOf, create, done, edit, openPage, page, press, read, site, text, type } from "./helpers.ts";

/** A revision by an agent. */
const agent = (id: string, content: string, reason = "") => cli(["update", id, ...(reason ? ["-m", reason] : [])], content);

const markers = () => page.locator(".change-marker");
const card = () => page.locator(".change-card:popover-open");

/** The markers that the page has settled on, in the order of the text, with what is beside each. */
async function marked() {
  await page.waitForLoadState("networkidle");

  return markers().evaluateAll((buttons) => {
    // Each marker is level with the top or the bottom of the element it belongs to.
    const blocks = [...document.querySelectorAll("article :is([data-mark], [data-removed-before], [data-removed-after])")].map((element) => ({
      element,
      box: (element.closest("pre") ?? element).getBoundingClientRect(),
    }));
    const near = (a: number, b: number) => Math.abs(a - b) < 1;

    return buttons.map((button) => {
      const { level, gap } = (button as HTMLElement).dataset;
      const { top, bottom } = button.getBoundingClientRect();
      const find = (name: string, fits: (box: DOMRect) => boolean) => blocks.find(({ element, box }) => element.hasAttribute(name) && fits(box))?.element.textContent?.trim();
      const bar = find("data-mark", (box) => near(box.top, top) && near(box.bottom, bottom));
      const before = find("data-removed-before", (box) => near(box.top, bottom));
      const after = find("data-removed-after", (box) => near(box.bottom, top));

      return gap ? { kind: before === undefined ? "after" : "before", level: Number(level), text: before ?? after } : { kind: "bar", level: Number(level), text: bar };
    });
  });
}

const levels = async () => (await marked()).map(({ text, level }) => [text, level]);

/** The tops of the blocks, from the top of the article, and its height and that of the page. */
const layout = () =>
  page.evaluate(() => {
    const article = document.querySelector("article")!.getBoundingClientRect();
    const tops = [...document.querySelectorAll(".note-text > *, .note-text li")].map((element) => element.getBoundingClientRect().top - article.top);

    return { height: article.height, page: document.documentElement.scrollHeight, tops };
  });

/** A point on the first line of the text that has the word, a little in. */
const onWord = (word: string) =>
  page.evaluate((word) => {
    const walker = document.createTreeWalker(document.querySelector("article")!, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const index = (walker.currentNode as Text).data.indexOf(word);
      if (index === -1) continue;

      const range = new Range();
      range.setStart(walker.currentNode, index + 2);
      range.setEnd(walker.currentNode, index + 3);
      const { x, y, width, height } = range.getBoundingClientRect();
      return { x: x + width / 2, y: y + height / 2 };
    }
    throw new Error(`No ${word}`);
  }, word);

const inViewport = (target: Locator) =>
  target.evaluate((element) => {
    const { left, top, right, bottom } = element.getBoundingClientRect();
    return left >= 0 && top >= 0 && right <= innerWidth && bottom <= innerHeight;
  });

test("a changed paragraph has a marker, and a card with the reason, the time and the old text", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph", "fix the wording");
  await read(id);

  assert.deepEqual(await marked(), [{ kind: "bar", level: 0, text: "second paragraph" }]);
  assert.match((await markers().getAttribute("aria-label"))!, /^Changed, Today, \d\d:\d\d$/);

  await markers().hover();
  await card().waitFor();
  const shown = await card().innerText();
  assert.match(shown, /fix the wording/);
  assert.match(shown, /Today, \d\d:\d\d/);
  assert.match(shown, /Before this change/);
  assert.match(shown, /second para\b(?!graph)/);
  // The text of the card is not the text of the note.
  assert.equal(await page.locator("article .change-card").count(), 0);
  assert.ok(await inViewport(card()));

  // The pointer goes to the card, which stays, and then away.
  await card().hover();
  await page.waitForTimeout(400);
  assert.ok(await card().isVisible());
  await page.mouse.move(900, 600);
  await card().waitFor({ state: "hidden" });
});

test("a revision without a reason says so", async () => {
  const id = create("Note\n\none\n\ntwo");
  agent(id, "Note\n\none\n\n2");
  await read(id);
  await markers().click();
  assert.match(await card().innerText(), /No reason given/);
});

test("a changed list item has a marker, in the line of the markers of the blocks", async () => {
  const id = create("List\n\nintro line\n\n- one\n- two\n- three");
  agent(id, "List\n\nintro text\n\n- one\n- 2\n- three", "numbers");
  await read(id);

  assert.deepEqual(await marked(), [
    { kind: "bar", level: 0, text: "intro text" },
    { kind: "bar", level: 0, text: "2" },
  ]);
  const [paragraph, item] = await markers().all();
  assert.equal((await paragraph.boundingBox())!.x, (await item.boundingBox())!.x);

  await item.click();
  const shown = await card().innerText();
  assert.match(shown, /Before this change/);
  assert.match(shown, /two/);
  assert.doesNotMatch(shown, /one|three/);
});

test("a removed paragraph has a marker at its place, and the card shows it", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para\n\nthird para");
  agent(id, "Note\n\nfirst para\n\nthird para", "cut");
  await read(id);

  assert.deepEqual(await marked(), [{ kind: "before", level: 0, text: "third para" }]);
  assert.match((await markers().getAttribute("aria-label"))!, /^Text removed, Today/);
  await markers().click();
  const shown = await card().innerText();
  assert.match(shown, /Removed text/);
  assert.match(shown, /second para/);
});

test("text removed at the end has a marker after the last block", async () => {
  const id = create("Note\n\nfirst para\n\nlast para");
  agent(id, "Note\n\nfirst para");
  await read(id);

  assert.deepEqual(await marked(), [{ kind: "after", level: 0, text: "first para" }]);
  await markers().click();
  assert.match(await card().innerText(), /last para/);
});

test("an added paragraph has a marker, and the card says it was added", async () => {
  const id = create("Note\n\nfirst para\n\nlast para");
  agent(id, "Note\n\nfirst para\n\nnew para\n\nlast para", "more");
  await read(id);

  assert.deepEqual(await marked(), [{ kind: "bar", level: 0, text: "new para" }]);
  await markers().click();
  const shown = await card().innerText();
  assert.match(shown, /This text was added/);
  assert.doesNotMatch(shown, /Before this change/);
});

test("if a place changed twice, the latest change decides", async () => {
  const id = create("Note\n\nfirst\n\nsecond");
  agent(id, "Note\n\nfirst\n\nsecond one", "early");
  agent(id, "Note\n\nfirst\n\nsecond two", "late");
  await read(id);

  assert.deepEqual(await levels(), [["second two", 0]]);
  await markers().click();
  const shown = await card().innerText();
  assert.match(shown, /late/);
  assert.doesNotMatch(shown, /early/);
  assert.match(shown, /second one/);
});

test("the markers stay after a reload", async () => {
  const id = create("Note\n\nfirst\n\nsecond");
  agent(id, "Note\n\nfirst\n\nsecond one");
  await read(id);
  const first = await marked();
  assert.equal(first.length, 1);

  await read(id);
  assert.deepEqual(await marked(), first);
});

test("the newest changes are bright, the two before are paler, older have none, and a new reading moves them on", async () => {
  const id = create("Note\n\none\n\ntwo\n\nthree\n\nfour\n\nfive");
  const base = ["one", "two", "three", "four", "five"];
  const change = (place: number, text: string) => {
    base[place] = text;
    agent(id, `Note\n\n${base.join("\n\n")}`);
  };
  change(0, "one!");
  change(1, "two!");
  change(2, "three!");
  change(3, "four!");

  // Never read here: only the latest is new.
  await read(id);
  assert.deepEqual(await levels(), [
    ["two!", 2],
    ["three!", 1],
    ["four!", 0],
  ]);

  // Two edits that are unread: both are new, and those that were new are older.
  change(4, "five!");
  change(0, "one!!");
  await read(id);
  assert.deepEqual(await levels(), [
    ["one!!", 0],
    ["three!", 2],
    ["four!", 1],
    ["five!", 0],
  ]);

  // Read again, with nothing new: the same.
  await read(id);
  assert.deepEqual(await levels(), [
    ["one!!", 0],
    ["three!", 2],
    ["four!", 1],
    ["five!", 0],
  ]);
});

test("the person's own edit gives no marker and does not make the others older", async () => {
  const id = create("Note\n\nfirst\n\nsecond\n\nthird");
  agent(id, "Note\n\nfirst\n\nsecond!\n\nthird!", "both");
  await edit(id);
  assert.equal(await markers().count(), 0);

  // The caret is at the end of the third, which the agent changed.
  await type(" and more");
  await done();
  assert.deepEqual(await levels(), [["second!", 0]]);

  await read(id);
  assert.deepEqual(await levels(), [["second!", 0]]);
  assert.equal(contentOf(id), "Note\n\nfirst\n\nsecond!\n\nthird! and more");
});

test("the person's own edit and then an agent's keep the first agent's marker, a step paler", async () => {
  const id = create("Note\n\nfirst\n\nsecond\n\nthird");
  agent(id, "Note\n\nfirst\n\nsecond!\n\nthird");
  await edit(id);
  await type(" and more");
  await done();

  agent(id, "Note\n\nfirst!\n\nsecond!\n\nthird and more");
  await read(id);
  assert.deepEqual(await levels(), [
    ["first!", 0],
    ["second!", 1],
  ]);
});

test("a note that was opened and then changed has no dot once it is opened again", async () => {
  const id = create("Dotted\n\nbody");
  const other = create("Other\n\nbody");
  await read(id);
  await read(other);

  const dot = page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"] [title="Changed since you read it"]`);
  assert.equal(await dot.count(), 0);
  agent(id, "Dotted\n\nbody changed");
  // The page asks for the notes every few seconds.
  await dot.waitFor({ timeout: 12_000 });

  await page.locator(`nav[aria-label=Notes] a[href="/notes/${id}"]`).click();
  await page.locator("article .note-text").waitFor();
  await dot.waitFor({ state: "detached" });
  assert.equal((await levels()).length, 1);
});

test("the text takes the same place with markers and without", async () => {
  const first = [
    "# Layout",
    "intro paragraph with some words",
    "## Section",
    "- one\n- two\n  - nested\n- three",
    "```\ncode line\n```",
    "| a | b |\n| - | - |\n| 1 | 2 |",
    "between paragraph",
    "> a quote",
    "1. first\n2. second",
    "closing paragraph",
    // So that the text is taller than the window, and the height of the article is that of the text.
    ...Array.from({ length: 12 }, (_, index) => `filler paragraph ${index}`),
  ];
  const changed = [...first];
  changed[1] = "intro paragraph with other words";
  changed[3] = "- one\n- 2\n  - nested\n- three";
  changed[4] = "```\ncode lines\n```";
  changed[5] = "| a | b |\n| - | - |\n| 1 | 3 |";
  changed[9] = "closing paragraph, changed";
  // A removal too, apart from the changes, which would take it in.
  changed.splice(7, 1);

  const id = create(first.join("\n\n"));
  agent(id, changed.join("\n\n"), "many");
  const plain = create(changed.join("\n\n"));

  await read(id);
  assert.equal((await marked()).length, 6);
  const withMarkers = await layout();
  await read(plain);
  assert.deepEqual(await marked(), []);
  assert.deepEqual(withMarkers, await layout());
});

test("a press on the text starts editing at that place, with markers as without", async () => {
  const content = "Press\n\nsome words here\n\nsecond line of words";
  const id = create(content);
  agent(id, content.replace("second line", "second changed line"));
  const plain = create(content.replace("second line", "second changed line"));

  const pressed = async (note: string) => {
    await read(note);
    await marked();
    const { x, y } = await onWord("changed");
    await page.mouse.click(x, y);
    await text().waitFor();
    await type("X");
    await done();
    return contentOf(note);
  };

  const withMarkers = await pressed(id);
  assert.match(withMarkers, /X/);
  assert.equal(withMarkers, await pressed(plain));
});

test("a press outside an open card only closes it", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph");
  await read(id);
  await marked();

  await markers().click();
  await card().waitFor();
  // The mouse is still over the marker, and a click pins the card: moving away does not close it.
  await page.mouse.move(900, 600);
  await page.waitForTimeout(400);
  assert.ok(await card().isVisible());

  const { x, y } = await onWord("first");
  await page.mouse.click(x, y);
  await card().waitFor({ state: "hidden" });
  assert.equal(await text().count(), 0);

  await page.mouse.click(x, y);
  await text().waitFor();
});

test("Escape closes the card and returns the focus to the marker", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph");
  await read(id);
  await marked();

  await markers().focus();
  await press("Enter");
  await card().waitFor();
  assert.equal(await markers().getAttribute("aria-expanded"), "true");

  await press("Tab");
  await press("Escape");
  await card().waitFor({ state: "hidden" });
  assert.equal(await markers().evaluate((button) => button === document.activeElement), true);
  assert.equal(await markers().getAttribute("aria-expanded"), "false");
});

test("there are no markers in the editor and in the history", async () => {
  const id = create("Note\n\none\n\ntwo");
  agent(id, "Note\n\none\n\ntwo!");
  await read(id);
  assert.equal((await marked()).length, 1);

  await press("e");
  await text().waitFor();
  assert.equal(await page.locator(".change-marker").count(), 0);
  await done();

  await page.goto(`${site}/notes/${id}/revisions`);
  await page.getByRole("navigation", { name: "Versions" }).waitFor();
  await page.waitForLoadState("networkidle");
  assert.equal(await page.locator(".change-marker").count(), 0);
});

test("an open card stays through a poll", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph", "kept");
  await read(id);
  await marked();

  await markers().evaluate((button) => void ((button as HTMLElement).dataset.probe = "same"));
  await markers().click();
  await card().waitFor();
  await page.mouse.move(900, 600);

  await page.waitForResponse((response) => response.url().endsWith(`/api/notes/${id}`) && response.request().method() === "GET", { timeout: 12_000 });
  await page.waitForTimeout(500);
  assert.match(await card().innerText(), /kept/);
  assert.equal(await markers().getAttribute("data-probe"), "same");
});

test("a note shows without markers if its history cannot be loaded, and gets them on a later poll", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph");
  await page.route("**/api/notes/*/revisions", (route) => route.abort());
  await read(id);

  assert.deepEqual(await marked(), []);
  assert.match(await page.locator("article").innerText(), /second paragraph/);

  await page.unroute("**/api/notes/*/revisions");
  await markers().first().waitFor({ timeout: 12_000 });
  assert.deepEqual(await levels(), [["second paragraph", 0]]);
});

test("a phone has markers in its margin, and a card that fits", async () => {
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const content = "Phone\n\nsome words here\n\n- one\n- two with a long text that wraps over a few lines on a narrow screen, to be sure\n\nlast paragraph";
  const id = create(content);
  agent(id, content.replace("- two with", "- two, changed, with").replace("some words here\n\n", ""), "on a phone, with a reason that is long enough to wrap over a line or two");
  await read(id);
  assert.equal((await marked()).length, 2);

  for (const button of await markers().all()) {
    const box = (await button.boundingBox())!;
    assert.ok(box.x >= 0 && box.width >= 24, JSON.stringify(box));
  }
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);

  await markers().first().tap();
  await card().waitFor();
  assert.ok(await inViewport(card()));
  assert.match(await card().innerText(), /on a phone/);

  // A tap outside closes it and does not start an edit. The next one does.
  const { x, y } = await onWord("Phone");
  await page.touchscreen.tap(x, y);
  await card().waitFor({ state: "hidden" });
  assert.equal(await text().count(), 0);
  await page.touchscreen.tap(x, y);
  await text().waitFor();
});

test("an edit from the keyboard starts at the first line on screen, beside a marker too", async () => {
  const content = Array.from({ length: 60 }, (_, index) => `line ${index}`).join("\n\n");
  const id = create(content);
  agent(id, content.replaceAll("line", "row"));
  await read(id);
  await marked();

  await page.evaluate(() => scrollTo(0, 900));
  await press("e");
  await text().waitFor();
  assert.equal(await page.evaluate(() => scrollY), 900);
  const top = await page.evaluate(() => getSelection()!.focusNode!.parentElement!.getBoundingClientRect().top);
  assert.ok(top > 0 && top < 120, String(top));
});

test("the markers stay beside their blocks when an image comes late", async () => {
  const image = "![](https://example.com/late.svg)";
  const id = create(`Image\n\n${image}\n\nbelow`);
  agent(id, `Image\n\n${image}\n\nbelow it`);

  let send = () => {};
  const asked = new Promise<void>((resolve) => (send = resolve));
  await page.route("https://example.com/late.svg", async (route) => {
    await asked;
    await route.fulfill({ contentType: "image/svg+xml", body: '<svg xmlns="http://www.w3.org/2000/svg" width="100" height="200"/>' });
  });
  await page.goto(`${site}/notes/${id}`);
  await markers().waitFor();

  const tops = () =>
    page.evaluate(() => ["article [data-mark]", ".change-marker"].map((selector) => document.querySelector(selector)!.getBoundingClientRect().top));
  const [early] = await tops();
  send();
  await page.waitForFunction(() => document.querySelector<HTMLImageElement>("article img")!.naturalHeight === 200);
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));

  const [block, marker] = await tops();
  assert.ok(block > early + 100, "the image moved the block");
  assert.equal(marker, block);
});

test("a card leaves the tags of the note colored", async () => {
  const id = create("Tags #idea\n\nold #draft");
  agent(id, "Tags #idea\n\nnew");
  const colored = () => page.evaluate(() => [...(CSS.highlights.get("tag") as unknown as Set<Range>)].filter((range) => range.startContainer.parentElement!.closest("article")).map(String));

  await read(id);
  await markers().click();
  await card().waitFor();
  assert.deepEqual(await colored(), ["#idea"]);

  await press("Escape");
  await card().waitFor({ state: "detached" });
  assert.deepEqual(await colored(), ["#idea"]);
});

test("typing leaves each tag colored once", async () => {
  await edit(create("Tags #idea\n\ntext"));
  await type(" and more");
  assert.deepEqual(await page.evaluate(() => [...(CSS.highlights.get("tag") as unknown as Set<Range>)].map(String)), ["#idea"]);
});

const openReady = async (id: string) => {
  await read(id);
  await markers().first().waitFor();
};

test("the card of a block taller than the window is on screen", async () => {
  const code = (last: string) => `Tall\n\n\`\`\`\n${"line\n".repeat(120)}${last}\n\`\`\``;
  const id = create(code("old"));
  agent(id, code("new"), "tall");
  await openReady(id);

  for (const scroll of [0, 1200]) {
    await page.evaluate((y) => scrollTo(0, y), scroll);
    const { x } = (await markers().boundingBox())!;
    await page.mouse.click(x + 10, 300);
    await card().waitFor();
    assert.ok(await inViewport(card()), `after a scroll of ${scroll}`);
    await press("Escape");
    await card().waitFor({ state: "hidden" });
  }
});

test("removed text that is back has no marker", async () => {
  const id = create("Note\n\nfirst\n\nsecond\n\nthird");
  agent(id, "Note\n\nfirst\n\nthird");
  await page.goto(`${site}/notes/${id}/revisions/1`);
  await page.getByRole("button", { name: "Restore this version" }).click();
  await page.locator("article .note-text").getByText("second").waitFor();
  assert.deepEqual(await marked(), []);
});

test("blocks that replace another number of blocks are one place", async () => {
  const id = create("Note\n\none\n\ntwo\n\nend");
  agent(id, "Note\n\nred\n\ngreen\n\nblue\n\nend");
  await openReady(id);

  assert.equal(await markers().count(), 1);
  const [bar, first, last] = await page.evaluate(() =>
    [".change-marker", "article p:nth-child(2)", "article p:nth-child(4)"].map((selector) => {
      const { top, bottom } = document.querySelector(selector)!.getBoundingClientRect();
      return { top, bottom };
    }),
  );
  assert.deepEqual(bar, { top: first.top, bottom: last.bottom });
  await markers().click();
  assert.match(await card().innerText(), /one\s+two/);
});

test("a reading cut short makes the note read, and its changes stay new", async () => {
  const id = create("Note\n\none\n\ntwo\n\nthree\n\nmine");
  await read(id);
  await marked();
  agent(id, "Note\n\none!\n\ntwo\n\nthree\n\nmine");
  agent(id, "Note\n\none!\n\ntwo!\n\nthree\n\nmine");
  agent(id, "Note\n\none!\n\ntwo!\n\nthree!\n\nmine");

  // The edit starts before the history has come.
  let held = true;
  await page.route("**/api/notes/*/revisions", (route) => (held ? undefined : route.continue()));
  await edit(id);
  assert.equal(await page.evaluate((id) => JSON.parse(localStorage.getItem("seen")!)[id], id), 4);
  held = false;
  await type(" edited");
  await done();
  assert.deepEqual(await levels(), [
    ["one!", 0],
    ["two!", 0],
    ["three!", 0],
  ]);
});

test("changes that come while the note is open are all new", async () => {
  const id = create("Note\n\none\n\ntwo\n\nthree\n\nfour");
  await read(id);
  await marked();

  const texts = ["one", "two", "three", "four"];
  for (const place of texts.keys()) {
    texts[place] += "!";
    agent(id, `Note\n\n${texts.join("\n\n")}`);
    // As on a return to the window, without the wait for the next poll.
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await page.locator("article").getByText(texts[place]).waitFor({ timeout: 12_000 });
    await page.waitForFunction((count) => document.querySelectorAll(".change-marker").length === count, place + 1);
  }
  assert.deepEqual(await levels(), texts.map((text) => [text, 0]));
});

test("footnotes and raw HTML have markers", async () => {
  const id = create("Note[^1]\n\n<div>old</div>\n\nend\n\n[^1]: old note");
  agent(id, "Note[^1]\n\n<div>new</div>\n\nend\n\n[^1]: new note");
  await openReady(id);

  const all = await marked();
  assert.equal(all.length, 2);
  assert.equal(all[0].text, "<div>new</div>");
  assert.match(all[1].text!, /^new note/);
});

test("an edit under an open card starts at the line on screen", async () => {
  const content = Array.from({ length: 60 }, (_, index) => `line ${index}`).join("\n\n");
  const id = create(content);
  agent(id, content.replace("line 10\n", "row 10\n"));
  await openReady(id);

  await markers().click();
  await card().waitFor();
  // The marker goes under the header, and its card over the first line on screen.
  const { y } = (await card().boundingBox())!;
  await page.evaluate((y) => scrollBy(0, y - 70), y);
  assert.ok(await page.evaluate(() => document.elementFromPoint(document.querySelector("article")!.getBoundingClientRect().left + 1, 80)!.closest(".change-card") !== null));
  const scroll = await page.evaluate(() => scrollY);
  await press("e");
  await text().waitFor();
  assert.equal(await page.evaluate(() => scrollY), scroll);
});

test("a press that closed a card does not block the text after the note changes", async () => {
  const id = create("Note\n\nfirst para\n\nsecond para");
  agent(id, "Note\n\nfirst para\n\nsecond paragraph");
  await openReady(id);
  await markers().click();
  await card().waitFor();
  const { x, y } = await onWord("first");
  await page.mouse.click(x, y);
  await card().waitFor({ state: "hidden" });

  await page.route("**/api/notes/*/revisions", (route) => route.abort());
  agent(id, "Note\n\nfirst para\n\nthird paragraph");
  await page.locator("article").getByText("third").waitFor({ timeout: 12_000 });
  await page.mouse.click(x, y);
  await text().waitFor();
});

test("a revision of an unknown author has no marker", async () => {
  const id = create("Note\n\none");
  agent(id, "Note\n\ntwo");
  await page.route("**/api/notes/*/revisions", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: (await response.json()).map((revision: object) => ({ ...revision, source: "" })) });
  });
  await read(id);
  assert.deepEqual(await marked(), []);
});

test("the person's edit of a list leaves the markers of its other items", async () => {
  const id = create("List\n\n-   one\n    -   nested\n-   two\n-   three");
  agent(id, "List\n\n-   one!\n    -   nested\n-   two\n-   three");
  await openReady(id);
  const { x, y } = await onWord("three");
  await page.mouse.click(x, y);
  await text().waitFor();
  await type("X");
  await done();
  // The editor wrote the whole list its own way.
  assert.match(contentOf(id), /^- one!/m);
  assert.match(contentOf(id), /X/);
  assert.equal((await marked()).length, 1);
});

const unread = () => page.locator(".change-marker[data-unread]").count();

test("what an agent changed since the last reading is blue, until the person leaves the note", async () => {
  const id = create("Note\n\none\n\ntwo\n\nthree");
  agent(id, "Note\n\none!\n\ntwo\n\nthree");
  // Never opened here: nobody knows what was read.
  await openReady(id);
  assert.equal(await unread(), 0);

  agent(id, "Note\n\none!\n\ntwo!\n\nthree");
  agent(id, "Note\n\none!\n\ntwo!");
  await read(id);
  await page.waitForFunction(() => document.querySelectorAll(".change-marker").length === 3);
  assert.equal(await unread(), 2);
  const looks = () => markers().evaluateAll((all) => all.map((button) => getComputedStyle(button).color));
  const [older, newer, removed] = await looks();
  assert.equal(newer, removed);
  assert.notEqual(older, newer);
  assert.match((await markers().nth(1).getAttribute("aria-label"))!, /, new$/);

  await openReady(id);
  assert.equal(await unread(), 0);
  assert.deepEqual(await levels(), [
    ["one!", 1],
    ["two!", 0],
    ["two!", 0],
  ]);
  assert.notEqual((await looks())[1], newer);
});

test("the icon is at the first line, in the margin", async () => {
  const blocks = ["# Title", "a paragraph long enough to wrap. ".repeat(8), "- item\n  - nested", "- [ ] task", "```\ncode\nmore\n```", "| a | b |\n| - | - |\n| 1 | 2 |", "> quote", "---"];
  const changed = ["# Title!", "a paragraph long enough to wrap! ".repeat(8), "- item!\n  - nested", "- [x] task", "```\ncode!\nmore\n```", "| a! | b |\n| - | - |\n| 1 | 2 |", "> quote!", "***"];
  // The words between them keep the lists apart.
  const join = (parts: string[]) => parts.map((part, index) => `${part}\n\nkept ${index}`).join("\n\n");
  const id = create(join(blocks));
  agent(id, join(changed));

  for (const width of [390, 1100]) {
    await page.setViewportSize({ width, height: 900 });
    await openReady(id);
    assert.equal(await markers().count(), blocks.length);
    const off = await markers().evaluateAll((buttons) => {
      const { left } = document.querySelector("article")!.getBoundingClientRect();
      const marked = [...document.querySelectorAll("article [data-mark]")];

      return buttons.map((button, index) => {
        const icon = button.querySelector("svg")!.getBoundingClientRect();
        const range = new Range();
        range.selectNodeContents(marked[index]);
        const line = [...range.getClientRects()].find(({ height, width }) => height > 8 && width > 2 && height < 60);
        const middle = icon.top + icon.height / 2;
        return { inside: icon.left >= 0 && icon.right <= left, atLine: !line || (middle > line.top && middle < line.bottom) };
      });
    });
    assert.deepEqual(off, blocks.map(() => ({ inside: true, atLine: true })), `at ${width}`);
  }
});

test("the place an open card is about is lit behind the text", async () => {
  const id = create("Note\n\none\n\ntwo\n\nend");
  agent(id, "Note\n\nred\n\ngreen\n\nblue\n\nend");
  await openReady(id);
  const place = page.locator(".change-place");
  assert.equal(await place.count(), 0);

  await markers().click();
  await card().waitFor();
  const [lit, first, last] = [await place.boundingBox(), await page.getByText("red").boundingBox(), await page.getByText("blue", { exact: true }).boundingBox()];
  assert.equal(lit!.y, first!.y);
  assert.equal(lit!.y + lit!.height, last!.y + last!.height);
  const { x, y } = await onWord("red");
  assert.equal(await page.evaluate(([x, y]) => document.elementFromPoint(x, y)!.textContent, [x, y]), "red");

  await press("Escape");
  await place.waitFor({ state: "detached" });
});

test("a change whose text could not be loaded is still new on the next reading", async () => {
  const id = create("Note\n\none\n\ntwo");
  const other = create("Other");
  await read(id);
  await marked();
  agent(id, "Note\n\none\n\ntwo!");

  await page.route("**/api/notes/*/revisions/*", (route) => route.abort());
  await read(id);
  assert.deepEqual(await marked(), []);
  await page.unroute("**/api/notes/*/revisions/*");
  // Reading another note, the failed load of this one is not tried again.
  await read(other);

  await openReady(id);
  assert.equal(await unread(), 1);
});

test("a change of the last block and of the footnotes are places of their own", async () => {
  const id = create("Note\n\nmiddle\n\nlast");
  agent(id, "Note\n\nmiddle\n\nlast![^b]\n\nkept\n\n[^a]: unused\n\n[^b]: used");
  await openReady(id);

  const all = await marked();
  assert.equal(all.length, 2);
  assert.match(all[1].text!, /^used/);
  const [bar, next] = [(await markers().first().boundingBox())!, (await page.getByText("kept").boundingBox())!];
  assert.equal(Math.round(bar.y + bar.height), Math.round(next.y + next.height));
});

test("removed text keeps its place when the block after it is changed", async () => {
  const id = create("Note\n\nfirst\n\ngone\n\nsecond\n\nthird");
  agent(id, "Note\n\nfirst\n\nsecond\n\nthird");
  agent(id, "Note\n\nfirst\n\nsecond!\n\nthird");
  await openReady(id);
  assert.deepEqual(await marked(), [
    { kind: "before", level: 1, text: "second!" },
    { kind: "bar", level: 0, text: "second!" },
  ]);
});
