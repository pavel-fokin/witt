/** Checks in Chrome the panel of tags, the list of notes and the row of tags over it, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, contentOf, create, edit, openPage, page, press, read, site, text, type } from "./helpers.ts";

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
const list = () => page.getByRole("navigation", { name: "Notes" });
const back = () => page.getByRole("link", { name: "Notes", exact: true });
/** Until the docked panel has stopped moving. */
const settled = () => page.waitForFunction(() => document.querySelector(".panel-dock")!.getAnimations().length === 0);
const scrolled = () => page.evaluate(() => window.scrollY);
const boxOf = async (element: ReturnType<typeof button>) => (await element.boundingBox())!;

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
  await page.locator("article .note-text").waitFor();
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
  await places().waitFor();

  // The user menu goes with the panel.
  await page.getByRole("button", { name: "tester" }).click();
  await page.getByRole("group", { name: "Theme" }).waitFor();
  await shortcut();
  await page.waitForFunction(() => !document.querySelector(":popover-open"));
  await shortcut();
  await places().waitFor();

  // Not while the search is over the page.
  await press("ControlOrMeta+k");
  await page.getByRole("dialog", { name: "Search" }).waitFor();
  await shortcut();
  assert.equal(await button().getAttribute("aria-expanded"), "true");
});

test("the docked panel stays beside the history", async () => {
  const id = create("With history\n\nfirst");
  cli(["write", id], "With history\n\nsecond");
  for (const width of [800, 1100]) {
    await desktop(width);
    await page.goto(`${site}/notes/${id}/revisions`);
    await page.getByRole("heading", { name: "History" }).waitFor();
    await places().waitFor();
    assert.equal(await button().getAttribute("aria-expanded"), "true");

    await shortcut();
    await places().waitFor({ state: "hidden" });
    assert.equal(await dialog().count(), 0);
    await shortcut();
    await places().waitFor();
  }
  // Beside the text the history has the way to the list too, and its own column.
  await back().waitFor();
  await page.getByRole("complementary", { name: "History" }).waitFor();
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
    await (width < 768 ? heading("All notes") : page.locator("article .note-text")).waitFor();
    assert.equal(await wider(), 0, `${width}`);

    if (width < 768) await button().click();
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

/**
 * Records, after each of the next frames is laid out, the width of the panel and how far from the top the character is.
 * A timeout set in a frame runs after its layout.
 */
const watch = (place: { paragraph: string; offset: number }) =>
  page.evaluate(({ paragraph, offset }) => {
    const element = [...document.querySelectorAll("article p")].find((p) => p.textContent.startsWith(`${paragraph} `))!;
    const dock = document.querySelector(".panel-dock")!;
    const frames: [width: number, top: number][] = [];
    Object.assign(window, { frames_: frames });
    const measure = () => {
      const range = new Range();
      range.setStart(element.firstChild!, offset);
      range.setEnd(element.firstChild!, offset + 1);
      frames.push([dock.getBoundingClientRect().width, range.getBoundingClientRect().top]);
      if (frames.length < 30) requestAnimationFrame(() => setTimeout(measure));
    };
    requestAnimationFrame(() => setTimeout(measure));
  }, place);

const watched = async () => {
  await page.waitForFunction(() => (window as unknown as { frames_: unknown[] }).frames_.length === 30);
  return page.evaluate(() => (window as unknown as { frames_: [number, number][] }).frames_);
};

/** A press of the mouse where the button is: a click of a locator can scroll the page first. */
const pressButton = async () => {
  const { x, y, width, height } = await boxOf(button());
  await page.mouse.click(x + width / 2, y + height / 2);
};

const longRead = () => {
  const paragraphs = Array.from({ length: 40 }, (_, i) => `Paragraph${i} ${"words that wrap onto more lines at another width ".repeat(6)}`);
  return create(`Long read\n\n${paragraphs.join("\n\n")}`);
};

// At 800px the text has another width with the panel, so it rewraps at every step. At 1100px it keeps its width.
for (const width of [800, 1100]) {
  test(`at ${width}px the line being read stays while the panel is hidden and shown, and after`, async () => {
    const id = longRead();
    await desktop(width);
    await read(id);
    await page.evaluate(() => window.scrollTo(0, 2000));

    for (const end of [0, 216]) {
      const before = (await firstLine())!;
      await watch(before);
      await pressButton();
      const frames = await watched();
      assert.ok(frames.some(([width]) => width > 0 && width < 216), "no frame was seen on the way, so this checks nothing of it");
      assert.equal(frames.at(-1)![0], end);
      const moved = Math.max(...frames.map(([, top]) => Math.abs(top - before.top)));
      assert.ok(moved < 2, `to ${end}px: the line moved by ${moved}px`);
      await settled();
    }
  });
}

test("the line being read stays in an old version too, below text that it shows as removed", async () => {
  const paragraphs = Array.from({ length: 40 }, (_, i) => `Paragraph${i} ${"words of a version of the note ".repeat(8)}`);
  const id = create(`Versions\n\n${paragraphs.join("\n\n")}`);
  cli(["write", id], `Versions\n\n${paragraphs.slice(6).join("\n\n")}`);
  await desktop();
  await page.goto(`${site}/notes/${id}/revisions/2`);
  await page.locator("article [data-change=removed]").first().waitFor();
  await page.evaluate(() => window.scrollTo(0, 2000));

  const before = (await firstLine())!;
  await watch(before);
  await shortcut();
  const frames = await watched();
  assert.equal(frames.at(-1)![0], 0);
  const moved = Math.max(...frames.map(([, top]) => Math.abs(top - before.top)));
  assert.ok(moved < 2, `the line moved by ${moved}px`);
});

test("the line stays when the panel is toggled again before it has stopped, and a page left meanwhile does not move", async () => {
  const id = longRead();
  await desktop(800);
  await read(id);
  await page.evaluate(() => window.scrollTo(0, 2000));

  const before = (await firstLine())!;
  await watch(before);
  await shortcut();
  await page.waitForFunction(() => {
    const { width } = document.querySelector(".panel-dock")!.getBoundingClientRect();
    return width > 0 && width < 100;
  });
  await shortcut();
  const frames = await watched();
  assert.equal(frames.at(-1)![0], 216);
  const moved = Math.max(...frames.map(([, top]) => Math.abs(top - before.top)));
  assert.ok(moved < 2, `the line moved by ${moved}px`);

  await shortcut();
  await back().click();
  await heading("All notes").waitFor();
  await settled();
  assert.equal(await scrolled(), 0);
  await shortcut();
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
  create("Focus\n\ntext");
  await phone();
  await page.goto(site);
  await page.getByRole("link", { name: "New note" }).focus();
  await shortcut();
  await dialog().waitFor();
  await press("Escape");
  await focusIs("Panel");

  // The button that opened it goes with the phone layout.
  await button().click();
  await dialog().waitFor();
  await resize(800);
  await dialog().waitFor({ state: "hidden" });
  await focusIs("Panel");
});

test("the dialog closes when the layout or the page changes", async () => {
  const id = create("Layout\n\ntext");
  await phone();
  await read(id);
  await back().click();
  await button().click();
  await dialog().waitFor();
  await resize(800);
  await dialog().waitFor({ state: "hidden" });
  await places().waitFor();

  await resize(390);
  await places().waitFor({ state: "hidden" });
  await button().click();
  await dialog().waitFor();
  await page.goBack();
  await dialog().waitFor({ state: "hidden" });
  // Here is no button for the panel.
  await focusIs("Notes");
});

test("the shortcut closes the user menu with the dialog", async () => {
  create("Menu\n\ntext");
  await phone();
  await page.goto(site);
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
  await page.goto(site);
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

for (const width of [800, 1100]) {
  test(`at ${width}px Markdown keeps its place about where it was as the panel is hidden and shown`, async () => {
    const paragraphs = Array.from({ length: 40 }, (_, i) => `Paragraph${i} ${"words that wrap onto more lines at another width ".repeat(7)}`);
    const id = create(`Long source\n\n${paragraphs.join("\n\n")}`);
    await desktop(width);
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
      await settled();
      assert.ok(Math.abs((await share()) - before) < 0.01, `${state}: ${await share()} and ${before}`);
    }
  });
}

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

test("from md up the address of the list shows it, and a note opens in its place", async () => {
  const id = create("Opened in place\n\ntext");
  await desktop();
  await page.goto(site);
  await heading("All notes").waitFor();
  await list().getByRole("link", { name: "Opened in place" }).click();
  await page.locator("article .note-text").waitFor();
  assert.equal(page.url(), `${site}/notes/${id}`);
  assert.equal(await list().count(), 0);

  await back().click();
  await list().waitFor();
  assert.equal(page.url(), `${site}/`);
});

test("from md up the way back returns to the same place and the same tags", async () => {
  fill([[40, "returned"]]);
  await desktop();
  await page.goto(site);
  await tag("returned").click();
  await heading("40 notes").waitFor();
  const last = list().getByRole("link", { name: "returned 3", exact: true });
  await last.scrollIntoViewIfNeeded();
  const before = await scrolled();
  assert.ok(before > 0);

  await last.click();
  await page.locator("article .note-text").waitFor();
  await back().click();
  await chip("Remove returned").waitFor();
  await page.waitForFunction((y) => window.scrollY === y, before);
});

test("a tag chosen in a note opens the list at its top, and the list keeps its new place", async () => {
  fill([[30, "chosen"]]);
  fill([[30, "deeper"]]);
  await desktop();
  await page.goto(site);
  const deep = list().getByRole("link", { name: "chosen 2", exact: true });
  await deep.scrollIntoViewIfNeeded();
  const old = await scrolled();
  await deep.click();
  await page.locator("article .note-text").waitFor();

  // The place of the list in every frame from its first one.
  await page.evaluate(() => {
    const places: number[] = [];
    Object.assign(window, { listPlaces: places });
    const look = () => {
      if (location.pathname === "/") places.push(window.scrollY);
      requestAnimationFrame(look);
    };
    requestAnimationFrame(look);
  });
  await tag("chosen").click();
  await heading("30 notes").waitFor();
  await focusIs("30 notes");
  await page.waitForFunction(() => (window as unknown as { listPlaces: number[] }).listPlaces.length > 5);
  assert.deepEqual(await page.evaluate(() => [...new Set((window as unknown as { listPlaces: number[] }).listPlaces)]), [0]);

  const next = list().getByRole("link", { name: "chosen 12", exact: true });
  await next.scrollIntoViewIfNeeded();
  const before = await scrolled();
  assert.notEqual(before, old);
  await next.click();
  await page.locator("article .note-text").waitFor();
  await back().click();
  await chip("Remove chosen").waitFor();
  await page.waitForFunction((y) => window.scrollY === y, before);

  // A step back to the entry that the choice made does not make it again.
  await list().getByRole("link", { name: "chosen 29", exact: true }).click();
  await page.locator("article .note-text").waitFor();
  await tag("deeper").click();
  await chip("Remove deeper").click();
  await heading("All notes").waitFor();
  await list().getByRole("link", { name: "deeper 29", exact: true }).click();
  await page.locator("article .note-text").waitFor();
  await page.goBack();
  await heading("All notes").waitFor();
  assert.equal(await chips().count(), 0);
});

test("a tag chosen during an edit saves it first", async () => {
  fill([[1, "saving"]]);
  const id = create("Kept first\n\nbefore");
  await desktop();
  await edit(id);
  await type(" and after");
  await tag("saving").click();
  await chip("Remove saving").waitFor();
  assert.match(contentOf(id), /before and after/);
});

test("a tag chosen during an edit that cannot be saved changes nothing", async () => {
  fill([[1, "refused"]]);
  const id = create("Refused\n\ntext");
  await desktop();
  await edit(id);
  await press("ControlOrMeta+a");
  await press("Backspace");
  await tag("refused").click();

  await page.getByRole("alert").filter({ hasText: "A note cannot be empty." }).waitFor();
  assert.equal(page.url(), `${site}/notes/${id}`);
  assert.equal(await tag("All notes").getAttribute("aria-current"), "true");
  assert.equal(await tag("refused").getAttribute("aria-current"), null);
  await back().click();
  await heading("All notes").waitFor();
  assert.equal(await chips().count(), 0);
});

test("the panel button is in the panel while it is shown, and at the left of the page header while not", async () => {
  const id = create("Button\n\ntext");
  for (const width of [800, 1100]) {
    await desktop(width);
    await read(id);
    const inPanel = async () => {
      const box = await boxOf(button());
      assert.ok(box.x > 150 && box.x + box.width <= 216, `in the panel: ${box.x}`);
      assert.ok(box.y < 60);
    };
    await inPanel();
    await button().focus();
    await press("Enter");
    await places().waitFor({ state: "hidden" });
    // The focus went with the button, and there is one only.
    assert.equal(await focused(), "Panel");
    assert.equal(await page.locator("#panel-button").count(), 1);
    assert.ok((await boxOf(button())).x < (await boxOf(back())).x);
    assert.ok((await boxOf(button())).x < 40);
    // Nothing of the hidden panel can have the focus or is read out.
    assert.equal(await tag("All notes").count(), 0);
    assert.ok(!(await page.locator(".panel-dock button").first().evaluate((row: HTMLElement) => (row.focus(), document.activeElement === row))));

    await back().click();
    await heading("All notes").waitFor();
    assert.ok((await boxOf(button())).x < (await boxOf(heading("All notes"))).x);
    await button().focus();
    await press("Enter");
    await places().waitFor();
    await settled();
    assert.equal(await focused(), "Panel");
    assert.equal(await page.locator("#panel-button").count(), 1);
    await inPanel();
  }
});

test("in the trash only Trash is marked as current", async () => {
  fill([[1, "binned"]]);
  await desktop();
  await page.goto(site);
  await tag("binned").click();
  await page.getByRole("link", { name: "Trash" }).click();
  await page.getByRole("heading", { name: "Trash" }).waitFor();
  assert.equal(await places().locator("[aria-current]").count(), 0);
  assert.equal(await page.getByRole("link", { name: "Trash" }).getAttribute("aria-current"), "page");
  await back().click();
  await chip("Remove binned").waitFor();
});

test("Not synced is said once, at the bottom of the docked panel or over the list", async () => {
  create("Unsynced\n\ntext");
  await desktop();
  await page.goto(site);
  await page.evaluate(() => (document.documentElement.dataset.unsynced = ""));
  const said = page.getByText("Not synced").filter({ visible: true });

  for (const [state, inPanel] of [["visible", true], ["hidden", false], ["visible", true]] as const) {
    await places().waitFor({ state });
    await settled();
    assert.equal(await said.count(), 1, state);
    assert.equal((await boxOf(said)).x < 216, inPanel, state);
    await shortcut();
  }
});

test("in the Mac app the page header leaves room for the buttons of the window, unless the panel is docked", async () => {
  const id = create("In the app\n\ntext");
  await desktop(800);
  await read(id);
  await page.evaluate(() => (document.documentElement.dataset.app = ""));
  const room = () => page.locator("main header").evaluate((header) => {
    const first = header.querySelector("a, button, input, h1")!;
    return first.getBoundingClientRect().left - header.getBoundingClientRect().left;
  });
  assert.ok((await room()) < 40);
  const dockHeader = () => page.locator(".panel-dock #panel-button").evaluate((button) => button.parentElement!.parentElement!.getBoundingClientRect().height);
  assert.equal(await dockHeader(), 60);

  await shortcut();
  await places().waitFor({ state: "hidden" });
  assert.equal(await room(), 80);

  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
  await page.getByRole("search").waitFor();
  assert.equal(await page.locator("main header").evaluate((header) => getComputedStyle(header).paddingLeft), "80px");
  // The panel comes back under the find bar too, and the room goes.
  await shortcut();
  await places().waitFor();
  assert.equal(await page.locator("main header").evaluate((header) => getComputedStyle(header).paddingLeft), "0px");
  await shortcut();
  await places().waitFor({ state: "hidden" });
  await press("Escape");

  await back().click();
  await heading("All notes").waitFor();
  assert.equal(await room(), 80);
  await page.evaluate(() => (document.documentElement.dataset.fullscreen = ""));
  assert.ok((await room()) < 40);
  await shortcut();
  await places().waitFor();
  assert.equal(await dockHeader(), 60);
});

test("in the Mac app the tools of an edit and the find bar lie over the text without the panel too", async () => {
  const id = create("Over the text\n\ntext");
  await desktop();
  await read(id);
  await page.evaluate(() => (document.documentElement.dataset.app = ""));
  await shortcut();
  await places().waitFor({ state: "hidden" });
  const right = async (element: ReturnType<typeof button>) => (({ x, width }) => x + width)(await boxOf(element));

  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Find in note" }).click();
  assert.equal(await right(page.getByRole("button", { name: "Close find" })), await right(page.locator("article")));
  await press("Escape");

  await page.locator("article p").last().dblclick();
  await page.locator(".ProseMirror").waitFor();
  assert.equal(await right(page.getByRole("button", { name: "Done" })), await right(page.locator(".ProseMirror")));
});

test("from md up the text of the list starts where the text of a note does", async () => {
  create("Aligned text\n\nbody");
  for (const width of [800, 1280]) {
    await desktop(width);
    for (const state of ["visible", "hidden"] as const) {
      await page.goto(site);
      await places().waitFor({ state });
      await settled();
      const row = list().getByText("Aligned text", { exact: true }).first();
      const inList = (await boxOf(row)).x;
      await row.click();
      await page.locator("article .note-text").waitFor();
      assert.equal((await boxOf(page.locator("article .note-text > *").first())).x, inList, `${width}, ${state}`);
      await shortcut();
    }
  }
});

const search = () => page.getByRole("dialog", { name: "Search" });
const searchField = () => page.getByRole("combobox", { name: "Search notes" });
const searchRow = () => page.getByRole("button", { name: "Search", exact: true });
const headerSearch = () => page.locator("main header").getByRole("button", { name: "Search" });
const newNote = () => page.getByRole("link", { name: "New note" });

test("the Search row of the docked panel opens the search, and no page header has a search button", async () => {
  const id = create("Rowfound\n\ntext");
  await desktop();
  await page.route(`**/api/notes/${id}`, (route) => route.fulfill({ status: 500 }));
  for (const [path, title] of [["/", "All notes"], ["/nowhere", "Not found"], [`/notes/${id}`, "Something went wrong"]]) {
    await page.goto(`${site}${path}`);
    await heading(title).waitFor();
    await searchRow().waitFor();
    assert.equal(await headerSearch().count(), 0, title);
  }
  await page.unroute(`**/api/notes/${id}`);
  await read(id);
  assert.equal(await headerSearch().count(), 0);

  const mac = process.platform === "darwin";
  assert.equal(await searchRow().getAttribute("aria-keyshortcuts"), mac ? "Meta+K" : "Control+K");
  // The key is for the eyes only.
  const key = searchRow().locator("kbd");
  assert.equal(await key.innerText(), mac ? "⌘K" : "Ctrl+K");
  assert.equal(await key.getAttribute("aria-hidden"), "true");
  assert.ok((await boxOf(searchRow())).y < (await boxOf(tag("All notes"))).y);

  await searchRow().click();
  await search().waitFor();
  await focusIs("Search notes");
  await press("Escape");
  await search().waitFor({ state: "hidden" });
});

test("an edit has the focus back after a search opened from the panel", async () => {
  const id = create("Searched meanwhile\n\nbefore");
  await desktop();
  await edit(id);
  await type(" and");
  await searchRow().click();
  await focusIs("Search notes");
  await press("Escape");
  await search().waitFor({ state: "hidden" });
  await type(" after");
  assert.match(await text().innerText(), /before and after/);
});

test("the Search row stays in place while the tags scroll", async () => {
  create(`Many\n\n${Array.from({ length: 60 }, (_, i) => `#still${i}`).join(" ")}`);
  await desktop();
  await page.goto(site);
  await tag("still0").waitFor();
  const before = await boxOf(searchRow());
  await places().evaluate((nav) => (nav.scrollTop = nav.scrollHeight));
  assert.ok((await places().evaluate((nav) => nav.scrollTop)) > 0);
  assert.deepEqual(await boxOf(searchRow()), before);
});

test("on a phone Search closes the panel and opens the search, ready to type", async () => {
  const id = create("Phonefound\n\ntext");
  await phone();
  await page.goto(site);
  await heading("All notes").waitFor();
  assert.equal(await searchRow().count(), 0);

  // Also when the panel was opened by the shortcut, with the focus elsewhere.
  for (const open of [() => button().click(), async () => (await newNote().focus(), await shortcut())]) {
    await open();
    await dialog().waitFor();
    assert.ok(await searchRow().locator("kbd").isHidden());

    await searchRow().tap();
    await type("phonef");
    await dialog().waitFor({ state: "hidden" });
    await focusIs("Search notes");
    assert.equal(await searchField().inputValue(), "phonef");

    await press("Escape");
    await search().waitFor({ state: "hidden" });
    assert.equal(await dialog().count(), 0);
    await focusIs("Panel");
  }

  await button().click();
  await searchRow().tap();
  await type("phonefound");
  await search().getByRole("status").filter({ hasText: "1 note" }).waitFor();
  await search().getByRole("option", { name: /^Phonefound/ }).tap();
  await page.locator("article .note-text").waitFor();
  assert.ok(page.url().endsWith(`/notes/${id}`));
  assert.equal(await dialog().count(), 0);
  await search().waitFor({ state: "hidden" });
});

test("an open note starts a new one, on a desktop and a phone", async () => {
  const id = create("From here\n\ntext");
  for (const device of [desktop, phone]) {
    await device();
    await read(id);
    assert.ok((await boxOf(newNote())).x < (await boxOf(page.getByRole("button", { name: "More actions" }))).x);
    assert.equal(await newNote().getAttribute("title"), "New note");
    await newNote().click();
    await text().waitFor();
    assert.ok(page.url().endsWith("/new"));
    // Not while editing.
    assert.equal(await newNote().count(), 0);
  }
});

test("the editor, the trash and the history have no link for a new note", async () => {
  const id = create("No link\n\nfirst");
  cli(["write", id], "No link\n\nsecond");
  for (const device of [desktop, phone]) {
    await device();
    await edit(id);
    assert.equal(await newNote().count(), 0);

    await page.goto(`${site}/trash`);
    await heading("Trash").waitFor();
    assert.equal(await newNote().count(), 0);

    await page.goto(`${site}/notes/${id}/revisions`);
    await page.getByRole("heading", { name: "History" }).waitFor();
    assert.equal(await newNote().count(), 0);
  }
});
