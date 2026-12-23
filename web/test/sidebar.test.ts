/** Checks in Chrome the panel of tags, the row of tags over the list and the column of notes, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, create, edit, openPage, page, press, read, site, text, type } from "./helpers.ts";

const phone = () => openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
const desktop = (width = 1100) => openPage({ viewport: { width, height: 760 } });

const button = () => page.getByRole("button", { name: "Panel", exact: true });
const dialog = () => page.getByRole("dialog", { name: "Panel" });
const places = () => page.getByRole("navigation", { name: "Places and tags" });
const heading = (name: string) => page.getByRole("heading", { name, exact: true });
const tag = (name: string) => places().getByRole("button", { name: new RegExp(`^${name}\\b`) });
const chips = () => page.getByRole("group", { name: "Narrow by tag" });
const offered = () => chips().getByRole("button").evaluateAll((buttons) => buttons.map((b) => b.firstElementChild!.textContent));
const shortcut = () => press(process.platform === "darwin" ? "Meta+Backslash" : "Control+Backslash");
const focused = () => page.evaluate(() => document.activeElement?.getAttribute("aria-label") ?? document.activeElement?.textContent);

/** Notes with these tags, each `count` times. */
const fill = (groups: [count: number, tags: string][]) =>
  groups.flatMap(([count, tags]) => Array.from({ length: count }, (_, i) => create(`${tags} ${i}\n\n${tags.split(" ").map((t) => `#${t}`).join(" ")}`)));

test("on a phone the panel is a dialog that a choice, Escape and a press outside close", async () => {
  fill([[2, "phone"]]);
  await phone();
  await page.goto(site);
  await heading("All notes").waitFor();
  assert.equal(await page.getByRole("link", { name: "Trash" }).count(), 0);

  await button().click();
  await dialog().waitFor();

  await press("Escape");
  await dialog().waitFor({ state: "hidden" });
  assert.equal(await focused(), "Panel");

  await button().click();
  await page.mouse.click(380, 400);
  await dialog().waitFor({ state: "hidden" });
  assert.equal(await focused(), "Panel");

  await button().click();
  await tag("phone").click();
  await dialog().waitFor({ state: "hidden" });
  await heading("2 notes").waitFor();
  assert.equal(await focused(), "2 notes");
  assert.equal(await page.getByRole("status").filter({ hasText: "2 notes" }).count(), 1);

  await button().click();
  assert.equal(await tag("phone").getAttribute("aria-current"), "true");
  await tag("All notes").click();
  await heading("All notes").waitFor();
  assert.equal(await chips().count(), 0);
});

test("the row narrows the list and keeps its order until the first tag goes", async () => {
  fill([
    [6, "main big"],
    [4, "main mid"],
    [1, "main small"],
    [3, "big mid"],
    [2, "big other"],
  ]);
  await desktop();
  await page.goto(site);
  await tag("main").click();
  await heading("11 notes").waitFor();
  assert.deepEqual(await offered(), ["main", "big", "mid", "small"]);

  await chips().getByRole("button", { name: "Narrow to main and big, 6 notes" }).click();
  await heading("6 notes").waitFor();
  assert.deepEqual(await offered(), ["main", "big", "mid", "small"]);
  assert.ok(await chips().getByRole("button", { name: "Narrow to main and big and mid, 0 notes" }).isDisabled());

  // The first tag goes, so the order is made from the next chosen one.
  await chips().getByRole("button", { name: "Remove main" }).click();
  await heading("11 notes").waitFor();
  assert.deepEqual(await offered(), ["big", "main", "mid", "other"]);
  assert.equal(await focused(), "11 notes");

  await chips().getByRole("button", { name: "Remove big" }).click();
  await heading("All notes").waitFor();
  assert.equal(await chips().count(), 0);
  assert.equal(await focused(), "All notes");
});

test("a tag of 10 notes or fewer is shown alone, and one that lost its notes can still be removed", async () => {
  const ids = fill([[10, "ten few"]]);
  await desktop();
  await page.goto(site);
  await tag("ten").click();
  assert.deepEqual(await offered(), ["ten"]);

  for (const id of ids) cli(["write", id], "No tag now");
  await heading("0 notes").waitFor();
  await page.getByText("No notes match").waitFor();
  await chips().getByRole("button", { name: "Remove ten" }).click();
  await heading("All notes").waitFor();
});

test("the docked panel is hidden and shown, also by the shortcut, and stays so after a reload", async () => {
  const id = create("Docked\n\ntext");
  await desktop();
  await read(id);
  await places().waitFor();
  assert.equal(await button().getAttribute("aria-expanded"), "true");

  await button().click();
  await places().waitFor({ state: "hidden" });
  await page.reload();
  await heading("All notes").waitFor();
  assert.equal(await places().count(), 0);
  assert.equal(await button().getAttribute("aria-expanded"), "false");

  await shortcut();
  await places().waitFor();
  assert.equal(await dialog().count(), 0);
  await tag("All notes").focus();
  await shortcut();
  await places().waitFor({ state: "hidden" });
  assert.equal(await focused(), "Panel");
  await shortcut();
});

test("while the history is beside the text, the docked panel gives way and opens as a dialog", async () => {
  const id = create("With history\n\nfirst");
  cli(["write", id], "With history\n\nsecond");
  await desktop();
  await page.goto(`${site}/notes/${id}/revisions`);
  await page.getByRole("complementary", { name: "History" }).waitFor();
  assert.equal(await places().count(), 0);

  await shortcut();
  await dialog().waitFor();
  await press("Escape");
  await dialog().waitFor({ state: "hidden" });
  await page.getByRole("complementary", { name: "History" }).waitFor();

  await press("Escape");
  await places().waitFor();
  assert.equal(await dialog().count(), 0);
});

test("on a phone the list is at its place after a visit to a note", async () => {
  fill([[30, "place"]]);
  await phone();
  await page.goto(site);
  const last = page.getByRole("link", { name: "place 3", exact: true });
  await last.scrollIntoViewIfNeeded();
  const before = await page.evaluate(() => window.scrollY);
  assert.ok(before > 0);

  await last.click();
  await page.locator("article .note-text").waitFor();
  await page.goBack();
  await heading("All notes").waitFor();
  await page.waitForFunction((y) => window.scrollY === y, before);
});

test("the page is never wider than the window, and many tags do not stretch it", async () => {
  const long = "a-very-long-tag-that-has-no-place-to-break-anywhere-in-it";
  const id = create(`${"Longwordwithoutanyspaces".repeat(8)}\n\n#${long} ${Array.from({ length: 60 }, (_, i) => `#many${i}`).join(" ")}`);
  fill([[11, long]]);

  for (const width of [320, 390, 768, 1100]) {
    await openPage({ viewport: { width, height: 760 }, hasTouch: width < 1000, isMobile: width < 1000 });
    if (width < 768) await page.goto(site);
    else await read(id);
    const wider = () => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    await heading("All notes").waitFor();
    assert.equal(await wider(), 0, `${width}`);

    if (width < 1024) await button().click();
    await tag("many0").waitFor();
    const scrolls = await places().evaluate((nav) => nav.scrollHeight > nav.clientHeight);
    assert.ok(scrolls, "the tags fit in the panel, so this checks nothing");
    assert.equal(await wider(), 0, `${width}`);
    // Trash stays in sight under the tags.
    assert.ok(await page.getByRole("link", { name: "Trash" }).evaluate((link) => link.getBoundingClientRect().bottom <= innerHeight));

    await tag(long).click();
    await chips().waitFor();
    assert.equal(await wider(), 0, `${width}`);
    await chips().getByRole("button", { name: `Remove ${long}` }).click();
  }
});

test("at 1100px the line being read stays when the panel is hidden and shown", async () => {
  const paragraphs = Array.from({ length: 40 }, (_, i) => `Paragraph${i} ${"words that wrap onto more lines at another width ".repeat(6)}`);
  const id = create(`Long read\n\n${paragraphs.join("\n\n")}`);
  await desktop();
  await read(id);
  await page.evaluate(() => window.scrollTo(0, 2000));

  /** The first character of the first line under the header, and how far from the top it is. */
  const firstLine = () =>
    page.evaluate(() => {
      const { left } = document.querySelector("article")!.getBoundingClientRect();
      for (let y = 80; ; y += 4) {
        const at = document.caretPositionFromPoint(left + 1, y);
        if (at?.offsetNode instanceof Text) {
          const range = new Range();
          range.setStart(at.offsetNode, at.offset);
          range.setEnd(at.offsetNode, at.offset + 1);
          return { paragraph: at.offsetNode.data.split(" ")[0], offset: at.offset, top: range.getBoundingClientRect().top };
        }
      }
    });
  const topOf = (place: { paragraph: string; offset: number }) =>
    page.evaluate(({ paragraph, offset }) => {
      const element = [...document.querySelectorAll("article p")].find((p) => p.textContent.startsWith(`${paragraph} `))!;
      const range = new Range();
      range.setStart(element.firstChild!, offset);
      range.setEnd(element.firstChild!, offset + 1);
      return range.getBoundingClientRect().top;
    }, place);

  for (const state of ["hidden", "visible"] as const) {
    const before = await firstLine();
    // A press of the mouse where the button is: a click of a locator can scroll the page first.
    const { x, y, width, height } = (await button().boundingBox())!;
    await page.mouse.click(x + width / 2, y + height / 2);
    await places().waitFor({ state });
    const top = await topOf(before);
    assert.ok(Math.abs(top - before.top) < 2, `${state}: ${top} and ${before.top}`);
  }
});

test("an edit keeps its caret and draft as the panel is hidden and shown", async () => {
  const id = create("Edited\n\nbefore");
  await desktop();
  await edit(id);
  await type(" one");
  await button().click();
  await places().waitFor({ state: "hidden" });
  await type(" two");
  await shortcut();
  await places().waitFor();
  await type(" three");
  assert.match((await text().textContent())!, /before one two three/);
});

/** Where each chip is in its row, and how wide, whatever the row is scrolled to. */
const placed = () =>
  chips().evaluate((row) =>
    [...row.children].map((chip) => {
      const { x, width } = chip.getBoundingClientRect();
      return `${chip.firstElementChild!.textContent} ${Math.round(x + row.scrollLeft)} ${Math.round(width)}`;
    }),
  );
const chip = (name: string | RegExp) => chips().getByRole("button", { name });
const focusIs = (name: string) =>
  page.waitForFunction((name) => (document.activeElement?.getAttribute("aria-label") ?? document.activeElement?.textContent) === name, name);
const resize = (width: number) => page.setViewportSize({ width, height: 760 });

test("no chip moves when a tag is added or removed", async () => {
  fill([
    [11, "still wide"],
    [2, "still narrow"],
    [1, "still wide other"],
  ]);
  for (const open of [phone, desktop]) {
    await open();
    await page.goto(site);
    if (open === phone) await button().click();
    await tag("still").click();
    const before = await placed();

    for (const name of [/^Narrow to still and wide,/, /^Narrow to still and wide and other,/, /^Remove wide/, /^Remove other/]) {
      await chip(name).click();
      assert.deepEqual(await placed(), before, `${name}`);
    }
  }
});

test("a chip that fades under the poll keeps the focus, and a press on it does nothing", async () => {
  const [both] = fill([[1, "fade gone"]]);
  fill([[11, "fade"]]);
  await desktop();
  await page.goto(site);
  await tag("fade").click();
  await chip(/^Narrow to fade and gone,/).focus();

  cli(["write", both], "Now without tags");
  await chip("Narrow to fade and gone, 0 notes").and(page.locator("[aria-disabled=true]")).waitFor();
  assert.equal(await focused(), "Narrow to fade and gone, 0 notes");
  await press("Enter");
  await heading("11 notes").waitFor();
  assert.equal(await chip(/^Remove/).count(), 1);
});

test("a chip that a poll takes away gives the focus to the heading", async () => {
  const [both] = fill([[1, "limit beyond"]]);
  fill([[10, "limit beyond"]]);
  await desktop();
  await page.goto(site);
  await tag("limit").click();
  await chip(/^Narrow to limit and beyond,/).focus();

  cli(["write", both], "Now without tags");
  await heading("10 notes").waitFor();
  assert.deepEqual(await offered(), ["limit"]);
  assert.equal(await focused(), "10 notes");
});

test("no chip moves when a poll takes a number to two digits", async () => {
  fill([[9, "digits nine last"], [3, "digits"]]);
  await desktop();
  await page.goto(site);
  await tag("digits").click();
  await chip("Narrow to digits and nine, 9 notes").waitFor();
  const before = await placed();

  fill([[1, "digits nine last"]]);
  await chip("Narrow to digits and nine, 10 notes").waitFor();
  assert.deepEqual(await placed(), before);
});

test("a tag that comes to share notes after the choice is added at the end of the row", async () => {
  fill([[11, "late early"]]);
  await desktop();
  await page.goto(site);
  await tag("late").click();
  const before = await placed();

  create("Later\n\n#late #newer");
  await chip(/^Narrow to late and newer,/).waitFor();
  assert.deepEqual((await placed()).slice(0, -1), before);
  assert.deepEqual(await offered(), ["late", "early", "newer"]);
});

test("a dialog closed without a choice gives the focus to the panel button on the page", async () => {
  const id = create("Focus\n\ntext");
  await desktop(800);
  await read(id);
  await page.getByRole("link", { name: "New note" }).focus();
  await shortcut();
  await dialog().waitFor();
  await press("Escape");
  await focusIs("Panel");

  // The button that opened it goes with the phone layout.
  await phone();
  await page.goto(site);
  await button().click();
  await dialog().waitFor();
  await resize(800);
  await dialog().waitFor({ state: "hidden" });
  await focusIs("Panel");
});

test("the dialog closes when the layout changes", async () => {
  const id = create("Layout\n\ntext");
  await desktop();
  await read(id);
  await button().click();
  await places().waitFor({ state: "hidden" });
  await resize(800);
  await button().click();
  await dialog().waitFor();
  await resize(1100);
  await dialog().waitFor({ state: "hidden" });

  await resize(800);
  await button().click();
  await dialog().waitFor();
  await resize(390);
  await dialog().waitFor({ state: "hidden" });
  // Here is no button for the panel.
  await focusIs("Notes");
});

test("the shortcut closes the user menu with the dialog", async () => {
  await desktop(800);
  await read(create("Menu\n\ntext"));
  await button().click();
  await page.getByRole("button", { name: "tester" }).click();
  await page.getByRole("group", { name: "Theme" }).waitFor();
  await shortcut();
  await dialog().waitFor({ state: "hidden" });
  await page.waitForFunction(() => !document.querySelector(":popover-open"));
});

test("the panel marks a chosen tag without notes, and All notes whenever nothing is chosen", async () => {
  const ids = fill([[1, "emptied"]]);
  await desktop();
  await page.goto(`${site}/trash`);
  assert.equal(await tag("All notes").getAttribute("aria-current"), "true");
  await tag("emptied").click();
  cli(["write", ids[0]], "No tag");
  await heading("0 notes").waitFor();
  assert.equal(await tag("emptied").getAttribute("aria-current"), "true");
  assert.match((await tag("emptied").textContent())!, /0/);
});

test("the row starts at its start after a choice, and shows the last chosen tag after a visit to a note", async () => {
  const many = Array.from({ length: 12 }, (_, i) => `side${i + 10}`).join(" ");
  fill([[11, `aside ${many}`]]);
  await phone();
  await page.goto(site);
  await button().click();
  await tag("aside").click();
  await chip(/and side21,/).click();

  const inSight = () =>
    chip("Remove side21").evaluate((chip) => {
      const { left, right } = chip.getBoundingClientRect();
      return left >= 0 && right <= innerWidth;
    });
  await page.getByRole("link", { name: /^aside / }).first().click();
  await page.locator("article .note-text").waitFor();
  await page.goBack();
  await chip("Remove side21").waitFor();
  assert.ok(await inSight());

  await button().click();
  await tag("aside").click();
  await chip("Remove aside").waitFor();
  assert.equal(await chips().evaluate((row) => row.scrollLeft), 0);
});

test("a focused row is not covered by Not synced", async () => {
  fill([[20, "covered"]]);
  for (const chosen of [false, true]) {
    await openPage({ viewport: { width: 400, height: 500 } });
    await page.goto(site);
    await page.evaluate(() => (document.documentElement.dataset.unsynced = ""));
    if (chosen) {
      await button().click();
      await tag("covered").click();
    }
    const links = page.getByRole("navigation", { name: "Notes" }).getByRole("link");
    await links.nth(15).focus();
    await page.evaluate(() => window.scrollBy(0, 200));
    for (let i = 0; i < 10; i++) {
      await press("Shift+Tab");
      const hidden = await page.evaluate(() => {
        const { x, y } = document.activeElement!.getBoundingClientRect();
        return !document.activeElement!.contains(document.elementFromPoint(x + 5, y + 2));
      });
      assert.ok(!hidden, `chosen: ${chosen}, step ${i}`);
    }
  }
});

test("Markdown keeps its place about where it was as the panel is hidden and shown", async () => {
  const paragraphs = Array.from({ length: 40 }, (_, i) => `Paragraph${i} ${"words that wrap onto more lines at another width ".repeat(7)}`);
  const id = create(`Long source\n\n${paragraphs.join("\n\n")}`);
  await desktop();
  await read(id);
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Edit as Markdown" }).click();
  await page.getByRole("textbox", { name: "Markdown" }).waitFor();
  // As in Safari, which keeps no place by itself.
  await page.addStyleTag({ content: "* { overflow-anchor: none }" });
  await page.evaluate(() => window.scrollTo(0, 2000));

  /** How far down the box the line under the header is. */
  const share = () =>
    page.getByRole("textbox", { name: "Markdown" }).evaluate((box) => {
      const { top, height } = box.getBoundingClientRect();
      return (80 - top) / height;
    });
  for (const state of ["hidden", "visible"] as const) {
    const before = await share();
    await shortcut();
    await places().waitFor({ state });
    assert.ok(Math.abs((await share()) - before) < 0.01, `${state}: ${await share()} and ${before}`);
  }
});

test("a title takes at most two lines", async () => {
  create(`Two lines ${"of a long title ".repeat(30)}`);
  for (const open of [phone, desktop]) {
    await open();
    await page.goto(site);
    const lines = await page
      .getByRole("navigation", { name: "Notes" })
      .getByText(/^Two lines/)
      .evaluate((title) => Math.round(title.getBoundingClientRect().height / parseFloat(getComputedStyle(title).lineHeight)));
    assert.equal(lines, 2);
  }
});

test("on a phone a note has the way back to the notes", async () => {
  const id = create("Way back\n\ntext");
  await phone();
  await read(id);
  await page.getByRole("link", { name: "Notes", exact: true }).click();
  await heading("All notes").waitFor();
});
