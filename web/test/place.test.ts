/** Checks in Chrome that an edit starts at the place where the person was reading. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { create, onWord, openPage, page, press, read, text, type } from "./helpers.ts";
import { changed, counter, panel } from "./review-helpers.ts";

const formulas = {
  "in a line": "Speedup $S(N)$ is bounded.",
  "between two dollars": "Speedup $$S(N)$$ is bounded.",
  "with escaped signs": "The set $\\{a,\\, b_i\\}$ is small.",
  "with an error": "Speedup $\\frac{1$ is bounded.",
  "in a block": "$$\nS(N)=\\frac{1}{s+(1-s)/N} \\\\\nx = \\sum_{i=1}^{n} a_i\n$$",
  "in a quote": "> Speedup:\n>\n> $$\n> a+b\n> $$",
  "in a code block": "```math\na+b\n```",
};

for (const [name, formula] of Object.entries(formulas)) {
  test(`a double click after a formula ${name} edits at that place`, async () => {
    await read(create(`Formulas\n\n${formula}\n\n${formula}\n\nThe first target here.`));
    await page.locator("article :is(.katex, .katex-error)").first().waitFor();
    const { x, y } = await onWord("target", false, 0);
    await page.mouse.dblclick(x, y);
    await text().waitFor();
    await type("!");
    assert.match(await text().innerText(), /The first !target here\./);
  });
}

test("a double click on a formula edits before it", async () => {
  await read(create("Formulas\n\nSpeedup $S(N)$ is bounded."));
  await page.locator("article .katex-html").dblclick();
  await text().waitFor();
  await type("!");
  assert.match(await text().innerText(), /Speedup !\$S\(N\)\$ is bounded\./);
});

for (const [name, formula] of Object.entries({ "in a line": "abc $x+y$", "in a block": "abc\n\n$$\nx+y\n$$", "in a list": "- abc $x+y$" })) {
  test(`a double click in the room under a formula ${name} edits after it`, async () => {
    await read(create(`Formulas\n\n${formula}`));
    const { x, bottom } = await page.locator("article").evaluate((article) => article.getBoundingClientRect());
    await page.mouse.dblclick(x + 300, bottom + 100);
    await text().waitFor();
    await type("!");
    assert.match(await text().innerText(), /\$!\s*$/);
  });
}

test("a double click beside a formula in a block edits after it, and one on its lower part before it", async () => {
  await read(create("Formulas\n\n$\\dfrac{a}{b}$ tall\n\n$$\nx+y\n$$"));
  const signs = (index: number) => page.locator("article .katex-html").nth(index).locator(".mord.mathnormal").last().boundingBox();
  const lower = (await signs(0))!;
  await page.mouse.dblclick(lower.x + 2, lower.y + lower.height - 4);
  await text().waitFor();
  await type("!");
  assert.match(await text().innerText(), /!\$\\dfrac/);
  await press("Escape");
  await page.locator("article .note-text").waitFor();

  const last = (await signs(1))!;
  await page.mouse.dblclick(last.x + 60, last.y + 5);
  await text().waitFor();
  await type("!");
  assert.match(await text().innerText(), /\$\$!\s*$/);
});

test("the text under a tall formula stays where it was from reading to editing and back", async () => {
  await openPage({ viewport: { width: 800, height: 400 } });
  await read(create(`Formulas\n\n$$\n\\begin{pmatrix} 1 \\\\ 2 \\\\ 3 \\\\ 4 \\\\ 5 \\\\ 6 \\end{pmatrix}\n$$\n\nUnder it\n\n${"text\n\n".repeat(60)}`));
  const top = () => page.locator(".note-text p").filter({ hasText: "Under it" }).evaluate((line) => line.getBoundingClientRect().top);
  await page.evaluate((by) => window.scrollBy(0, by), (await top()) - 76);
  await press("e");
  await text().waitFor();
  assert.ok(Math.abs((await top()) - 76) < 8, `editing: ${await top()}`);
  await press("Escape");
  await page.locator("article .note-text").waitFor();
  assert.ok(Math.abs((await top()) - 76) < 8, `reading: ${await top()}`);
});

test("text after formulas stays where it was from reading to editing and back", async () => {
  await openPage({ viewport: { width: 800, height: 400 } });
  await read(create(`Formulas\n\n${Array.from({ length: 30 }, (_, i) => `Line${i}x with $x_{${i}}$ in it.\n\n$$\n\\frac{a}{b}\n$$`).join("\n\n")}`));
  await page.getByText("Line20x").scrollIntoViewIfNeeded();
  await page.evaluate(() => window.scrollBy(0, 150));
  const { x, y } = await onWord("Line20x");
  await page.mouse.dblclick(x, y);
  await text().waitFor();
  const top = () => page.getByText("Line20x").evaluate((line) => line.getBoundingClientRect().top + 12);
  assert.ok(Math.abs((await top()) - y) < 4, `editing: ${await top()} and ${y}`);
  // Not with the button, as Playwright may scroll before it presses one.
  await press("Escape");
  await page.locator("article .note-text").waitFor();
  assert.ok(Math.abs((await top()) - y) < 4, `reading: ${await top()} and ${y}`);
});

test("text after a formula that changed stays where it was as the review opens and closes", async () => {
  // The page would still be on its way to the first change.
  await openPage({ viewport: { width: 800, height: 500 }, reducedMotion: "reduce" });
  const lines = Array.from({ length: 30 }, (_, i) => `Line${i}x with $x_{${i}}$ in it.\n\n$$\n\\frac{a}{b}\n$$`).join("\n\n");
  await changed(`Formulas\n\nFirst $a+b$ here.\n\n${lines}`, `Formulas\n\nFirst $a+b+c+d$ here.\n\n${lines}`);
  const top = () => page.locator(".note-text p").filter({ hasText: "Line15x" }).evaluate((line) => line.getBoundingClientRect().top);
  await counter().waitFor();
  await page.evaluate((by) => window.scrollBy(0, by), (await top()) - 76);

  // The review goes to its first change, so only the way back can keep the line.
  await counter().evaluate((button: HTMLElement) => button.click());
  await panel().waitFor();
  await page.evaluate((by) => window.scrollBy(0, by), (await top()) - 76);
  await panel().getByRole("button", { name: "Close changes" }).evaluate((button: HTMLElement) => button.click());
  await panel().waitFor({ state: "detached" });
  assert.ok(Math.abs((await top()) - 76) < 4, `${await top()}`);
});

const source = () => page.getByRole("textbox", { name: "Markdown" });

/** Not as Playwright presses a button: it may scroll the page before. */
const editSource = async () => {
  for (const name of ["More actions", "Edit as Markdown"]) await page.getByRole("button", { name }).evaluate((button: HTMLElement) => button.click());
  await source().waitFor();
};

/** The line of the source with the caret, and how far from the top of the window the caret is. */
const caretLine = () =>
  source().evaluate((box: HTMLTextAreaElement) => {
    const { value, selectionStart: at } = box;
    const line = value.slice(value.lastIndexOf("\n", at - 1) + 1).split("\n")[0];
    const copy = box.parentElement!.appendChild(document.createElement("div"));
    copy.style.cssText = `position: absolute; width: ${box.clientWidth}px`;
    copy.textContent = value;
    const range = new Range();
    range.setStart(copy.firstChild!, at);
    range.setEnd(copy.firstChild!, at + 1);
    const top = range.getBoundingClientRect().top - copy.getBoundingClientRect().top + box.getBoundingClientRect().top;
    copy.remove();
    return { line, top };
  });

const section = (i: number) =>
  [
    `## Section${i} with **bold** and \\*stars\\*`,
    `Text${i}a &mdash; and $x_{${i}}$ goes on to a [link](https://example.com/Text${i}b/in/the/next/line)\nText${i}b in the next line ![Text${i}c alt](/Text${i}c.png)\nText${i}c under it`,
    `- item${i}a\n  - item${i}b\n- [ ] task${i}`,
    `> quote${i}a\n> quote${i}b`,
    `\`\`\`typescript\ntype A${i} = 1;\nconst code${i}a = 1;\nconst code${i}b = 2;\n\`\`\``,
    `| head${i} | b |\n| --- | --- |\n| cell${i} | d |`,
    "$$\n\\frac{a}{b}\n$$",
  ].join("\n\n\n");

test("Markdown opens at the line that was read, as high as it was", async () => {
  await openPage({ viewport: { width: 800, height: 500 } });
  const id = create(`# Title\n\n${Array.from({ length: 12 }, (_, i) => section(i)).join("\n\n")}`.replaceAll("\n", "\r\n"));
  for (const word of ["Section9", "Text9a", "Text9b", "Text9c under", "item9b", "quote9a", "type A9", "code9b", "cell9"]) {
    await read(id);
    // At the line that an edit goes on from.
    const { y } = await onWord(word);
    await page.evaluate((by) => window.scrollBy(0, by), y - 88);
    const { y: top } = await onWord(word);
    await editSource();
    const caret = await caretLine();
    assert.ok(caret.line.includes(word), `${word}: ${caret.line}`);
    assert.ok(Math.abs(caret.top - (top - 10)) < 12, `${word}: ${caret.top} and ${top}`);
  }
});

test("Markdown opens at the footnote that was read", async () => {
  await openPage({ viewport: { width: 800, height: 500 } });
  const lines = (count: number, line: (i: number) => string) => Array.from({ length: count }, (_, i) => line(i)).join("\n\n");
  await read(create(`# Title\n\n${lines(40, (i) => `Text${i}[^${i}] and again[^${i}]`)}\n\n${lines(40, (i) => `[^${39 - i}]: Footnote${39 - i} has words.`)}\n\n[^none]: ${"Never referred to. ".repeat(20)}\n\n${lines(20, () => "The end.")}`));
  const { y } = await onWord("Footnote5");
  await page.evaluate((by) => window.scrollBy(0, by), y - 88);
  await editSource();
  // The line is found left of the number, so it can be the one above.
  assert.match((await caretLine()).line, /Footnote[45] /);
});

test("Markdown opens at its start from the top of a note", async () => {
  await read(create(`# Title\n\n${"text\n\n".repeat(60)}`));
  await editSource();
  assert.equal(await source().evaluate((box: HTMLTextAreaElement) => box.selectionStart), 0);
  assert.equal(await page.evaluate(() => scrollY), 0);
});
