/** Checks in Chrome the way back from a note that was opened by a link in a note, and that the header has room for it. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, page, press, read, site, text, toEnd, type } from "./helpers.ts";
import { boxOf, button, desktop, dialog, focused, focusIs, heading, phone, scrolled, back as backTo } from "./list-helpers.ts";
import { agent, changed, close, count, open, paragraphs, unread } from "./review-helpers.ts";

const linkTo = (id: string, name: string) => `[${name}](witt://notes/${id})`;
const follow = (name: string) => page.locator("article").getByRole("link", { name, exact: true }).click();

test("links lead on from note to note, and each step back returns to the place left, also after a reload", async () => {
  const filler = paragraphs(40).join("\n\n");
  const c = create("Third\n\nthe end");
  const b = create(`Second\n\n${filler}\n\n${linkTo(c, "on to third")}\n\n${filler}`);
  const a = create(`**First** note\n\n${filler}\n\n${linkTo(b, "on to second")}\n\n${filler}`);

  /** Follows a link in the middle of the screen, and says how far the page was scrolled. */
  const leave = async (link: string) => {
    await page.getByRole("link", { name: link }).evaluate((element) => element.scrollIntoView({ block: "center" }));
    const at = await scrolled();
    await follow(link);
    return at;
  };
  const isAt = (at: number) => page.waitForFunction((at) => Math.abs(window.scrollY - at) < 2, at);

  await read(a);
  const inFirst = await leave("on to second");
  await backTo("First note").waitFor();
  // With its name, where there is room.
  assert.ok((await boxOf(backTo("First note").locator("span"))).width > 1);
  const inSecond = await leave("on to third");
  await backTo("Second").waitFor();
  await page.reload();
  assert.equal(await backTo("Second").getAttribute("href"), `/notes/${b}`);

  await backTo("Second").click();
  await backTo("First note").waitFor();
  await isAt(inSecond);
  await backTo("First note").click();
  await page.waitForURL(`${site}/notes/${a}`);
  await isAt(inFirst);
  await backTo().waitFor();
  // A step back, and no new entry.
  await page.goForward();
  await page.waitForURL(`${site}/notes/${b}`);
});

test("a link of a note to itself keeps the way back there was, and makes none", async () => {
  const a = create("Itself\n\ntext");
  cli(["write", a], `Itself\n\n${linkTo(a, "here again")}`);
  const b = create(`Before\n\n${linkTo(a, "to itself")}`);

  await read(b);
  await follow("to itself");
  await backTo("Before").waitFor();
  const entries = await page.evaluate(() => history.length);
  await follow("here again");
  await backTo("Before").waitFor();
  assert.equal(await page.evaluate(() => history.length), entries);

  // By the list first: the same address again would be a reload.
  await page.goto(site);
  await read(a);
  await follow("here again");
  await backTo().waitFor();

  await page.goto(`${site}/notes/${a}/revisions/2`);
  await follow("here again");
  await page.waitForURL(`${site}/notes/${a}`);
  await backTo().waitFor();
});

test("the way back from an edit saves the text on the way", async () => {
  const b = create("Edited\n\ntext");
  const a = create(`Start\n\n${linkTo(b, "to edit")}`);
  await read(a);
  await follow("to edit");
  await backTo("Start").waitFor();
  await press("e");
  await text().waitFor();
  await toEnd();
  await type(" and more");
  await backTo("Start").click();
  await page.waitForURL(`${site}/notes/${a}`);
  await page.getByRole("link", { name: "to edit" }).waitFor();
  assert.match(contentOf(b), /text and more/);
});

test("a link to a deleted note leads to a page with the same way back", async () => {
  const gone = create("Gone\n\ntext");
  const a = create(`Keeper\n\n${linkTo(gone, "to the deleted")}`);
  await read(a);
  assert.ok((await page.request.delete(`${site}/api/notes/${gone}`)).ok());
  await follow("to the deleted");
  await heading("Not found").waitFor();
  await backTo("Keeper").click();
  await page.waitForURL(`${site}/notes/${a}`);
});

test("a double press goes one step back", async () => {
  const b = create("Pressed twice\n\ntext");
  const a = create(`Slow\n\n${linkTo(b, "to press")}`);
  await page.goto(site);
  await read(a);
  await follow("to press");
  await backTo("Slow").waitFor();
  await page.route(`**/api/notes/${a}`, async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 500));
    await route.continue();
  });
  await backTo("Slow").dblclick({ delay: 20 });
  await page.getByRole("link", { name: "to press" }).waitFor();
  assert.equal(page.url(), `${site}/notes/${a}`);
});

test("on a phone the panel opens from a note and leads to the list and to the search", async () => {
  const id = create("On the phone\n\ntext");
  await phone();
  await read(id);
  await button().tap();
  await dialog().getByRole("button", { name: /^All notes/ }).tap();
  // The focus goes along to what was chosen, and not back to the button.
  await focusIs("All notes");

  await read(id);
  await button().tap();
  await dialog().getByRole("button", { name: "Search" }).tap();
  await page.getByRole("button", { name: "Cancel" }).waitFor();
});

test("on a phone the way back is in the corner and the panel beside it, and in a list or with a mouse the panel is first", async () => {
  const id = create("In the corner\n\ntext");
  const first = () => page.locator("main header").evaluate((header) => [...header.querySelectorAll("a, button")].slice(0, 2).map((control) => [control.getAttribute("aria-label"), control.getBoundingClientRect().x]));

  await phone();
  await read(id);
  assert.deepEqual(await first(), [["Back to All notes", 8], ["Panel", 56]]);
  await backTo().tap();
  await heading("All notes").waitFor();
  assert.deepEqual((await first())[0], ["Panel", 8]);

  // There the way back has its label.
  await desktop(600);
  await read(id);
  assert.deepEqual((await first()).map(([name]) => name), ["Panel", "Back to All notes"]);
});

test("the pages that the panel leads to have their heading where the list has it, and no way back", async () => {
  const look = (name: string) =>
    page.locator("main header").getByRole("heading", { name, exact: true }).evaluate((h1) => {
      const { x, y, height } = h1.getBoundingClientRect();
      return { x, y, height, font: getComputedStyle(h1).font };
    });
  const places = [["Archive", "/archive"], ["Recently deleted", "/trash"], ["Settings", "/settings/access"]];

  for (const device of [phone, desktop]) {
    await device();
    await page.goto(site);
    const list = await look("All notes");
    for (const [name, path] of places) {
      await page.goto(site + path);
      assert.deepEqual(await look(name), list, name);
      assert.equal(await page.getByRole("heading", { level: 1 }).count(), 1, name);
      assert.equal(await page.getByRole("link", { name: /^Back to/ }).count(), 0, name);
    }
  }

  // From the dialog of the panel the focus goes to the heading.
  await page.request.put(`${site}/api/notes/${create("In a place")}/archive`);
  await page.request.delete(`${site}/api/notes/${create("In the trash")}`);
  await phone();
  await page.goto(site);
  for (const [name] of places) {
    await button().tap();
    if (name === "Settings") await dialog().getByRole("button", { name: "tester" }).tap();
    await dialog().getByRole("link", { name }).tap();
    await heading(name).waitFor();
    await focusIs(name);
  }
  // A link on the page itself leaves it where it is, and so does a step back.
  await page.getByRole("link", { name: "Access" }).press("Enter");
  await page.waitForFunction(() => !history.state.usr);
  assert.equal(await focused(), "Access");
  await page.goBack();
  await heading("Recently deleted").waitFor();
  assert.notEqual(await focused(), "Recently deleted");
});

test("a text that is read fades out under the header, which takes no press there, and not while it is edited, searched or reviewed", async () => {
  const lines = paragraphs(60);
  const fades = () => page.locator("main header").evaluate((header) => getComputedStyle(header, "::before").backgroundImage.startsWith("linear-gradient"));

  await changed(lines.join("\n\n"), lines.map((line) => `${line}!`).join("\n\n"));
  assert.ok(await fades());
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
  assert.ok(!(await fades()));
  await page.getByRole("button", { name: "Close find" }).click();
  assert.ok(await fades());

  await open();
  assert.ok(!(await fades()));
  await close();

  // A line that is half under the header, pressed where it starts to be seen.
  const line = page.locator("article p").nth(20);
  await line.evaluate((line) => window.scrollBy(0, line.getBoundingClientRect().top - 44));
  await page.mouse.dblclick((await boxOf(line)).x + 10, 56);
  await text().waitFor();
  assert.ok(!(await fades()));
});

/** Fails if controls of the header lie over each other or outside the window, and says which parts of their text are seen. */
async function header(width: number, smallest: number) {
  const found = await page.locator("main header").evaluate((header) => {
    const seen = (element: Element | null) => !!element && element.getBoundingClientRect().width > 1;
    return {
      controls: [...header.querySelectorAll("a, button")].filter(seen).map((control) => {
        const { left, right, width } = control.getBoundingClientRect();
        return { name: control.getAttribute("aria-label") ?? control.textContent, left, right, width, whole: control.scrollWidth <= control.clientWidth };
      }),
      back: seen(header.querySelector("a[href] > span")),
      word: seen(header.querySelector("button[aria-expanded] span span")),
    };
  });
  const controls = found.controls.sort((a, b) => a.left - b.left);
  const all = `${width}px ${JSON.stringify(controls)}`;
  assert.equal(controls.length, 5, all);
  assert.ok(controls.every(({ left, right, width: own }, i) => left >= (i ? controls[i - 1].right - 0.1 : 0) && right <= width && own >= smallest - 0.1), all);
  // The counter is not squeezed.
  assert.ok(controls.every(({ name, whole }) => !/change/.test(name!) || whole), all);
  return found;
}

const long = "A title that is much too long for the header of any phone";
const counts = [1, 12, 123];

for (const [device, widths, smallest] of [["a phone", [320, 360, 390], 44], ["the Mac app", [380], 32]] as const) {
  test(`the header of a note on ${device} has room for the way back and the counter`, async () => {
    const mac = device === "the Mac app";
    const notes = counts.map((length) => ({ length, lines: paragraphs(length), id: create(paragraphs(length).join("\n\n")) }));
    const source = create(`${long}\n\n${notes.map(({ length, id }) => linkTo(id, `to ${length}`)).join("\n\n")}`);
    await (mac ? desktop(380) : phone());
    if (mac) await page.addInitScript(() => document.addEventListener("DOMContentLoaded", () => (document.documentElement.dataset.app = "")));
    for (const { lines, id } of notes) {
      await read(id);
      await page.waitForLoadState("networkidle");
      agent(id, lines.map((line) => `${line}!`).join("\n\n"));
    }

    const fits = async (length: number, isNew: boolean) => {
      for (const width of widths) {
        await page.setViewportSize({ width, height: 700 });
        assert.equal(await unread(), isNew);
        const { back, word } = await header(width, smallest);
        // The word goes only where three digits do not fit.
        assert.equal(word, !(length === 123 && (width === 320 || mac)), `${length} at ${width}px`);
        // A phone shows only the arrow, however much room there is.
        if (!mac) assert.ok(!back, `${length} at ${width}px`);
      }
      await page.getByRole("button", { name: new RegExp(`^${length} changes?\\b`) }).waitFor();
    };
    const fromList = async (id: string) => {
      await read(id);
      await backTo().waitFor();
      await count();
    };
    const fromSource = async (length: number) => {
      await read(source);
      await follow(`to ${length}`);
      await backTo(long).waitFor();
      await count();
    };

    for (const isNew of [true, false]) {
      for (const { length, id } of notes) {
        await fromList(id);
        if (!isNew) {
          await open();
          await close();
        }
        await fits(length, isNew);
        await fromSource(length);
        await fits(length, isNew);
      }
    }
  });
}
