/** Checks in Chrome the panel of a review, its steps, and editing, finding and copying beside it, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, onWord, openPage, page, press, read, site, text, type } from "./helpers.ts";
import { agent, changed, close, count, counter, next, noAnchoring, open, panel, paragraphs, poll, position, reason } from "./review-helpers.ts";

const focused = (target: ReturnType<typeof page.locator>) => target.evaluate((element) => element === document.activeElement);

test("the panel has the reason, the place and the steps, which go round", async () => {
  await changed("Note\n\none\n\ntwo\n\nthree", "Note\n\none!\n\ntwo\n\nthree", ["Note\n\none!\n\ntwo\n\nthree!", "why not"]);
  await open();
  assert.ok(await focused(panel()));
  assert.equal(await panel().evaluate((element) => getComputedStyle(element).outlineStyle), "none");
  assert.equal(await position(), "2 of 2, changed");
  assert.equal(await reason(), "why not");
  assert.match(await panel().locator("p").nth(1).innerText(), /^\w.* · .*\d/);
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

test("closing a review with the find bar open gives the focus to the find input", async () => {
  await changed("Note\n\none", "Note\n\ntwo");
  await open();
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
  await close();
  await panel().waitFor({ state: "hidden" });
  assert.ok(await focused(page.getByRole("search").getByRole("textbox")));
});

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

test("a review that closes as no changes are left gives the focus to the actions button", async () => {
  const id = await changed("Note\n\none", "Note\n\ntwo");
  await open();
  agent(id, "Note\n\none");
  await poll();
  await panel().waitFor({ state: "hidden" });
  assert.equal(await counter().count(), 0);
  assert.ok(await focused(page.getByRole("button", { name: "More actions" })));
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
    // None over another: the panel, the way back, the counter, the new note and the actions.
    assert.equal(header.length, 5);
    header.sort((a, b) => a.left - b.left);
    assert.ok(header.every(({ left }, i) => i === 0 || left >= header[i - 1].right), JSON.stringify(header));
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
