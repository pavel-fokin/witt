/** Checks in Chrome the panel of places and tags, docked and as a dialog, and what it does to the page beside it, as a person sees them. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { cli, create, edit, page, press, read, site, text, type } from "./helpers.ts";
import { back, boxOf, button, chip, desktop, dialog, fill, focused, focusIs, heading, openTag, phone, place, places, scrolled, settled, shortcut, tagsPlace } from "./list-helpers.ts";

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

const resize = (width: number) => page.setViewportSize({ width, height: 760 });

test("on a phone the panel is a dialog that a choice, Escape, its button and a press outside close", async () => {
  fill([[2, "phone"]]);
  await phone();
  await page.goto(site);
  await heading("All notes").waitFor();
  assert.equal(await place("All notes").count(), 0);

  await button().click();
  await dialog().waitFor();

  await press("Escape");
  await dialog().waitFor({ state: "hidden" });
  assert.equal(await focused(), "Panel");

  await button().click();
  await dialog().getByRole("button", { name: "Close" }).click();
  await dialog().waitFor({ state: "hidden" });
  assert.equal(await focused(), "Panel");

  await button().click();
  await page.mouse.click(380, 400);
  await dialog().waitFor({ state: "hidden" });
  assert.equal(await focused(), "Panel");

  await button().click();
  await openTag("phone");
  await dialog().waitFor({ state: "hidden" });
  await heading("2 notes").waitFor();
  assert.equal(await focused(), "2 notes");
  assert.equal(await page.getByRole("status").filter({ hasText: "2 notes" }).count(), 1);

  await button().click();
  assert.equal(await places().locator("[aria-current]").count(), 0);
  await place("All notes").click();
  await heading("All notes").waitFor();
  assert.equal(await chip(/^Remove/).count(), 0);
});

/**
 * Points on the screen where a swipe would move the page in Safari. Unlike Chrome, it contains a scroll only in a box that has
 * something to scroll, and a box with overflow: auto does not take over the touch-action from around it.
 */
const leaks = () =>
  page.evaluate(() => {
    const movesPage = (from: Element | null) => {
      for (let element = from; element; element = element.parentElement) {
        const { touchAction, overflowY, overscrollBehaviorY } = getComputedStyle(element);
        if (!/auto|manipulation|pan-y/.test(touchAction)) return false;
        if (overflowY === "auto" || overflowY === "scroll") return element.scrollHeight <= element.clientHeight || overscrollBehaviorY !== "contain";
      }
      return true;
    };
    const found: string[] = [];
    for (let y = 2; y < innerHeight; y += 8) {
      for (let x = 2; x < innerWidth; x += 24) if (movesPage(document.elementFromPoint(x, y))) found.push(`${x},${y}`);
    }
    return found;
  });

test("on a phone no swipe over the panel, its menu or the search moves the page under it", async () => {
  fill([[2, "swipe"]]);
  await phone();
  await page.goto(site);

  await button().click();
  await place("All notes").waitFor();
  assert.deepEqual(await leaks(), []);

  await dialog().locator("[popovertarget]").first().click();
  await dialog().getByRole("group", { name: "Theme" }).waitFor();
  assert.deepEqual(await leaks(), []);
  await press("Escape");

  await dialog().getByRole("button", { name: "Search" }).click();
  const search = page.getByRole("dialog", { name: "Search" });
  await search.getByRole("group", { name: "Tags" }).waitFor();
  assert.deepEqual(await leaks(), []);

  await search.getByRole("combobox").fill("no note has this");
  await search.getByText("Nothing found").waitFor();
  assert.deepEqual(await leaks(), []);
});

test("the panel opened by a press shows no focus ring, and by a key one that the list does not clip", async () => {
  create("Ring\n\ntext");
  await phone();
  await page.goto(site);
  const ring = () =>
    place("All notes").evaluate((row) => {
      const { outlineStyle, outlineWidth, outlineOffset } = getComputedStyle(row);
      return { shown: outlineStyle !== "none", outside: parseFloat(outlineWidth) + parseFloat(outlineOffset) };
    });

  await button().focus();
  for (const open of [() => press("Enter"), shortcut]) {
    await focusIs("Panel");
    await open();
    await dialog().waitFor();
    assert.match((await focused())!, /^All notes/);
    assert.deepEqual(await ring(), { shown: true, outside: 0 });
    await press("Escape");
    await dialog().waitFor({ state: "hidden" });
  }

  // Chrome shows no ring here by itself: only Safari has to be told.
  await button().click();
  await dialog().waitFor();
  assert.match((await focused())!, /^All notes/);
  assert.equal((await ring()).shown, false);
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
  await place("All notes").focus();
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
  // The list has to be longer than the window, or it could not move.
  fill([[30, "filler"]]);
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
  await focusIs("Panel");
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
    assert.equal(await place("All notes").count(), 0);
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

test("the trash is in the panel while it has notes, or while the person is there", async () => {
  await desktop();
  const link = places().getByRole("link", { name: "Recently deleted" });
  await read(create("Goes to trash"));
  await places().waitFor();
  assert.equal(await link.count(), 0);

  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click();
  await link.waitFor();
  assert.match((await link.textContent())!, /1 note$/);

  await link.click();
  await heading("Recently deleted").waitFor();
  await page.getByRole("button", { name: "Restore Goes to trash" }).click();
  await page.getByText("No deleted notes.").waitFor();
  assert.match((await link.textContent())!, /0 notes$/);

  await place("All notes").click();
  await heading("All notes").waitFor();
  assert.equal(await link.count(), 0);
});

test("in the trash, and on the page of tags, only its own row is marked as current", async () => {
  const [, id] = fill([[2, "binned"]]);
  await page.request.delete(`${site}/api/notes/${id}`);
  await desktop();
  await page.goto(site);
  await openTag("binned");
  await page.getByRole("link", { name: "Recently deleted" }).click();
  await page.getByRole("heading", { name: "Recently deleted" }).waitFor();
  assert.equal(await places().locator("[aria-current]").count(), 1);
  assert.equal(await page.getByRole("link", { name: "Recently deleted" }).getAttribute("aria-current"), "page");
  await page.goBack();
  await chip("Remove binned").waitFor();

  await place("All notes").click();
  await tagsPlace().click();
  await heading("Tags").waitFor();
  assert.equal(await places().locator("[aria-current]").count(), 1);
  assert.equal(await tagsPlace().getAttribute("aria-current"), "page");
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
  const dockHeader = () => page.locator(".panel-dock #panel-button").evaluate((button) => button.closest("div")!.getBoundingClientRect().height);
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

test("in the Mac app the button that closes the dialog lies over the rows, with the buttons of the window and without", async () => {
  create("Narrow app\n\ntext");
  await phone();
  await page.goto(site);
  await page.evaluate(() => (document.documentElement.dataset.app = ""));
  await button().click();
  const close = dialog().getByRole("button", { name: "Close" });

  for (const fullscreen of [false, true]) {
    await page.evaluate((on) => document.documentElement.toggleAttribute("data-fullscreen", on), fullscreen);
    const { y, height } = await boxOf(close);
    assert.ok(y >= 0 && y + height <= (await boxOf(dialog().getByRole("button", { name: "Search" }))).y, `fullscreen ${fullscreen}: ${y}`);
  }
  await close.click();
  await dialog().waitFor({ state: "hidden" });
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
