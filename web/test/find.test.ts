/** Checks "Find in note" in Chrome, as a person would. The notes are in a folder that is thrown away. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, edit, openPage, page, press, read, text, type } from "./helpers.ts";

const bar = () => page.getByRole("search", { name: "Find in note" });
const input = () => bar().getByRole("textbox");
const count = () => bar().getByRole("status").innerText();

/** As the app on the Home Screen, where ⌘F is ours. */
const standalone = () =>
  page.addInitScript(() => {
    const real = window.matchMedia.bind(window);
    window.matchMedia = (query) => real(query === "(display-mode: standalone)" ? "all" : query);
  });

/** The texts of all the matches and of the current one. */
const marked = () =>
  page.evaluate(() => ({
    all: [...CSS.highlights.get("find")!].map(String),
    current: [...CSS.highlights.get("find-current")!].map(String),
  }));

const open = async () => {
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
};

test("the menu opens the bar, and Enter goes round the matches", async () => {
  await read(create("Fruit\n\napple, Apple and APPLE"));
  await open();
  assert.ok(await input().evaluate((element) => element === document.activeElement));
  assert.equal(await count(), "");

  await type("apple");
  assert.equal(await count(), "1 / 3");
  assert.deepEqual(await marked(), { all: ["apple", "Apple", "APPLE"], current: ["apple"] });

  await press("Enter");
  await press("Enter");
  assert.equal(await count(), "3 / 3");
  await press("Enter");
  assert.equal(await count(), "1 / 3");
  await press("Shift+Enter");
  assert.equal(await count(), "3 / 3");

  await type("x");
  assert.equal(await count(), "0 / 0");
  assert.ok(await bar().getByRole("button", { name: "Next match" }).isDisabled());
});

test("letters of any case match, across bold and never across blocks", async () => {
  await read(create("Слова\n\nСо**сто**яние и СОСТОЯНИЕ\n\nконец\n\nначало"));
  await open();

  await type("состояние");
  assert.deepEqual((await marked()).all, ["Состояние", "СОСТОЯНИЕ"]);

  await input().fill("конецначало");
  assert.equal(await count(), "0 / 0");
  await input().fill("конец начало");
  assert.equal(await count(), "0 / 0");
});

test("Escape closes the bar, takes the marks away and gives the focus back", async () => {
  await read(create("Close\n\nword"));
  await open();
  await type("word");
  await press("Escape");

  assert.equal(await bar().count(), 0);
  assert.deepEqual(await marked(), { all: [], current: [] });
  assert.ok(await page.getByRole("button", { name: "More actions" }).evaluate((button) => button === document.activeElement));
});

test("⌘F while editing keeps the edit, and typing after goes on at the match", async () => {
  await standalone();
  const id = create("Editing\n\nfirst needle here\n\nthe last line");
  await edit(id);

  await press("ControlOrMeta+f");
  await type("needle");
  assert.equal(await count(), "1 / 1");
  await bar().click({ position: { x: 2, y: 2 } });
  await input().click();
  assert.equal(await bar().count(), 1);

  await press("Escape");
  assert.equal(await bar().count(), 0);
  assert.ok(await text().isVisible());
  await type("s");
  await done();
  assert.equal(contentOf(id), "Editing\n\nfirst needles here\n\nthe last line");
});

test("with no match the text gets its selection back, and the matches follow the typing", async () => {
  await standalone();
  const id = create("Back\n\nend");
  await edit(id);

  await press("ControlOrMeta+f");
  await type("absent");
  await press("Escape");
  await type("!");

  await press("ControlOrMeta+f");
  await type("end");
  assert.equal(await count(), "1 / 1");
  await text().click();
  await press("ControlOrMeta+ArrowDown");
  await type(" end");
  await bar().getByRole("status").filter({ hasText: "/ 2" }).waitFor();
  await press("ControlOrMeta+f");
  assert.equal(await page.evaluate(() => String(getSelection())), "end");
  await press("Escape");
  await done();
  assert.equal(contentOf(id), "Back\n\nend! end");
});

test("in a browser ⌘F is left alone", async () => {
  await read(create("Browser\n\ntext"));
  await page.evaluate(() => window.addEventListener("keydown", (event) => void (document.body.dataset.prevented = String(event.defaultPrevented))));
  await press("ControlOrMeta+f");

  assert.equal(await page.evaluate(() => document.body.dataset.prevented), "false");
  assert.equal(await bar().count(), 0);
  await page.getByRole("button", { name: "More actions" }).click();
  assert.equal(await page.getByRole("button", { name: "Find in note" }).locator("kbd").count(), 0);
});

test("a match far down or far to the side is scrolled to", async () => {
  await read(create(`Long\n\n${"line\n\n".repeat(60)}\`\`\`\n${"x ".repeat(200)}needle\n\`\`\``));
  await open();
  await type("needle");

  const inView = await page.evaluate(() => {
    const [match] = CSS.highlights.get("find-current")!;
    const { left, right, top, bottom } = (match as Range).getBoundingClientRect();
    return left >= 0 && right <= innerWidth && top >= 60 && bottom <= innerHeight;
  });
  assert.ok(inView);
});

test("the bar fits a narrow phone", async () => {
  await openPage({ viewport: { width: 320, height: 640 }, hasTouch: true, isMobile: true });
  await read(create(`Narrow\n\n${"a ".repeat(150)}`));
  await open();
  await type("a");

  for (const name of ["Previous match", "Next match", "Close find"]) {
    const box = (await bar().getByRole("button", { name }).boundingBox())!;
    assert.ok(box.width >= 44 && box.height >= 44 && box.x + box.width <= 320, `${name}: ${JSON.stringify(box)}`);
  }
  assert.ok((await input().boundingBox())!.width >= 80);
});

/** Puts the caret of the editor in the paragraph with `words`, so many characters from its start. */
const putCaret = (words: string, offset: number) =>
  text()
    .locator("p", { hasText: words })
    .evaluate((paragraph, at) => {
      (paragraph.closest("[contenteditable]") as HTMLElement).focus();
      getSelection()!.collapse(document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT).nextNode(), at);
    }, offset);

test("closing the bar from the text leaves the caret where it is", async () => {
  await standalone();
  const id = create("Stay\n\nneedle\n\nlast");
  await edit(id);

  await press("ControlOrMeta+f");
  await type("needle");
  await text().getByText("last").click();
  await putCaret("last", 4);
  await type(" one");
  await bar().getByRole("button", { name: "Close find" }).click();
  await type(" two");
  await done();
  assert.equal(contentOf(id), "Stay\n\nneedle\n\nlast one two");
});

test("spaces around the query do not hide matches", async () => {
  await read(create("Spaces\n\na needle, a needle"));
  await open();

  await type("needle ");
  assert.equal(await count(), "1 / 2");
  await input().fill(" needle");
  assert.equal(await count(), "1 / 2");
});

test("the current match stays at its place when the text changes", async () => {
  await standalone();
  await edit(create("Place\n\ntop\n\nneedle a\n\nneedle b\n\nneedle c"));
  const currentIn = () => page.evaluate(() => [...CSS.highlights.get("find-current")!].map((match) => (match as Range).startContainer.parentElement!.textContent));

  await press("ControlOrMeta+f");
  await type("needle");
  await press("Enter");
  assert.equal(await count(), "2 / 3");

  // A new match above.
  await putCaret("top", 3);
  await type(" needle");
  await bar().getByRole("status").filter({ hasText: "3 / 4" }).waitFor();
  assert.deepEqual(await currentIn(), ["needle b"]);

  // Right before the current match.
  await putCaret("needle b", 0);
  await type("x ");
  assert.equal(await count(), "3 / 4");
  assert.deepEqual(await currentIn(), ["x needle b"]);

  // Inside it, which breaks it: the next one is current.
  await putCaret("needle b", 4);
  await type("-");
  await bar().getByRole("status").filter({ hasText: "3 / 3" }).waitFor();
  assert.deepEqual(await currentIn(), ["needle c"]);
});

test("the edit can be finished with the bar open", async () => {
  await standalone();
  await edit(create("Finish\n\nneedle"));

  await press("ControlOrMeta+f");
  await type("needle");
  await text().getByText("needle").click();
  // A change, so the save takes a moment before the editor goes.
  await type("s");
  await press("Escape");
  await page.locator("article .note-text").waitFor();
  assert.equal(await bar().count(), 0);
});
