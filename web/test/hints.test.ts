/** Checks in Chrome the hints of the buttons that have only an icon to see. */
import assert from "node:assert/strict";
import { test } from "node:test";
import type { Locator } from "playwright-core";
import { cli, create, edit, openPage, page, press, read, site } from "./helpers.ts";
import { dialog } from "./list-helpers.ts";

const mac = process.platform === "darwin";
const button = (name: string) => page.getByRole("button", { name, exact: true });
const newNote = () => page.getByRole("link", { name: "New note", exact: true });
const panelButton = () => button("Panel");
const hint = (control: Locator) => control.locator("xpath=following-sibling::*[@role='tooltip']");
const away = async () => {
  await page.mouse.move(0, page.viewportSize()!.height - 1);
};

const formatting = ["To-do list", "List", "Heading", "Subheading", "Bold", "Italic", "Strikethrough", "Code", "Clear formatting", "Link", "Code block"];

/** Every one of these has one hint, and no `title` says it a second time. */
async function hasHints(controls: Locator[]) {
  for (const control of controls) {
    await control.waitFor();
    assert.equal(await control.getAttribute("title"), null, `${control}`);
    assert.equal(await hint(control).count(), 1, `${control}`);
  }
}

/** Shows the hint, and checks that nothing cuts it or lies over it: all its corners are in the window and are its own. */
async function liesInside(control: Locator) {
  await away();
  await control.hover();
  await hint(control).waitFor();
  const cut = await hint(control).evaluate((tooltip) => {
    const box = tooltip.firstElementChild!.getBoundingClientRect();
    // Otherwise the point finds what is under it.
    (tooltip as HTMLElement).style.pointerEvents = "auto";
    const corners = [box.left + 3, box.right - 3].flatMap((x) => [box.top + 3, box.bottom - 3].map((y) => [x, y]));
    const own = corners.every(([x, y]) => tooltip.contains(document.elementFromPoint(x, y)));
    (tooltip as HTMLElement).style.pointerEvents = "";
    const inWindow = box.left >= 0 && box.top >= 0 && box.right <= innerWidth && box.bottom <= innerHeight;
    return inWindow && own ? null : box.toJSON();
  });
  assert.equal(cut, null, `${control}`);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), page.viewportSize()!.width);
}

/** A note with two changes by an agent, to review. */
async function reviewed() {
  const id = create("Changed\n\none\n\ntwo\n\nthree");
  await read(id);
  cli(["write", id], "Changed\n\nfirst\n\ntwo\n\nlast", "claude");
  await read(id);
  await page.getByRole("button", { name: /^\d+ changes?\b/ }).click();
  await page.getByRole("complementary", { name: "Changes" }).waitFor();
  await page.waitForFunction(() => document.querySelector(".review-panel")!.getAnimations().length === 0);
  return id;
}

test("a hint comes after a moment of hover, at once by keyboard, and goes on a click and on Escape", async () => {
  await read(create("Hints\n\ntext"));

  // The two are side by side, so Tab goes from one to the other.
  for (const [control, neighbour, key] of [
    [button("More actions"), newNote(), "Tab"],
    [newNote(), button("More actions"), "Shift+Tab"],
  ] as const) {
    await away();
    const start = Date.now();
    await control.hover();
    assert.equal(await hint(control).isVisible(), false);
    await hint(control).waitFor();
    const took = Date.now() - start;
    assert.ok(took >= 240 && took < 900, `${took}ms`);

    await press("Escape");
    await hint(control).waitFor({ state: "hidden" });

    await away();
    await neighbour.focus();
    await press(key);
    assert.equal(await hint(control).isVisible(), true);
    await press("Escape");
    await hint(control).waitFor({ state: "hidden" });
    await control.blur();
  }

  // Its own menu takes the hint away, also when the focus comes back to the button.
  await button("More actions").click();
  await page.getByRole("group", { name: "Note actions" }).waitFor();
  assert.equal(await hint(button("More actions")).isVisible(), false);
  await press("Tab");
  await press("Shift+Tab");
  assert.ok(await button("More actions").evaluate((element) => element === document.activeElement));
  assert.equal(await hint(button("More actions")).isVisible(), false);
  await press("Escape");

  await away();
  await newNote().hover();
  await hint(newNote()).waitFor();
  await newNote().click();
  await page.locator("[contenteditable=true]").waitFor();
  assert.ok(page.url().endsWith("/new"));
});

test("a button with only an icon has a hint and no title", async () => {
  await page.goto(site);
  await hasHints([newNote(), panelButton()]);
  assert.equal(await hint(newNote()).textContent(), "New note");

  const id = await reviewed();
  await hasHints([newNote(), panelButton(), button("More actions"), button("Previous change"), button("Next change"), button("Close changes")]);
  assert.equal(await hint(button("Close changes")).textContent(), "Close");

  await button("More actions").click();
  await page.getByRole("button", { name: "Find in note" }).click();
  await hasHints([button("Previous match"), button("Next match"), button("Close find")]);
  assert.equal(await hint(button("Close find")).textContent(), "Close");

  await edit(id);
  await hasHints([...formatting.map(button), button("Done"), panelButton()]);

  await page.goto(`${site}/notes/${id}/revisions`);
  await hasHints([button("Close"), panelButton()]);
  assert.equal(await hint(button("Close")).textContent(), "CloseEsc");
});

for (const width of [800, 1280]) {
  test(`the hints lie inside a window ${width}px wide`, async () => {
    await openPage({ viewport: { width, height: 700 } });
    const id = await reviewed();
    for (const name of ["Previous change", "Next change", "Close changes"]) await liesInside(button(name));
    await liesInside(button("More actions"));
    await liesInside(newNote());

    await edit(id);
    for (const app of [false, true]) {
      await page.evaluate((app) => document.documentElement.toggleAttribute("data-app", app), app);
      // Shown, then hidden.
      for (const expanded of ["true", "false"]) {
        await page.waitForFunction(() => document.querySelector(".panel-dock")!.getAnimations().length === 0);
        assert.equal(await panelButton().getAttribute("aria-expanded"), expanded);
        await liesInside(panelButton());
        assert.equal(await hint(panelButton()).textContent(), `Panel${mac ? "⌘" : "Ctrl+"}\\`);
        await liesInside(button("To-do list"));
        await liesInside(button("Done"));
        await panelButton().click();
      }
    }
  });
}

test("the focus that a script gives to a button brings no hint", async () => {
  create("Scripted\n\ntext");
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await page.goto(site);
  await panelButton().tap();
  await dialog().getByRole("button", { name: "Search" }).tap();
  await page.keyboard.type("scr");
  await button("Cancel").tap();
  await page.waitForFunction(() => document.activeElement?.id === "panel-button");
  assert.equal(await hint(panelButton()).isVisible(), false);

  await openPage({ viewport: { width: 1100, height: 700 } });
  await page.goto(site);
  await panelButton().focus();
  await press("Enter");
  await page.waitForFunction(() => document.activeElement?.id === "panel-button" && document.activeElement.ariaExpanded === "false");
  assert.equal(await hint(panelButton()).isVisible(), false);
});

test("a hint takes no press from what is under it", async () => {
  await page.goto(site);
  await panelButton().hover();
  await hint(panelButton()).waitFor();
  const { x, y, width, height } = (await hint(panelButton()).boundingBox())!;
  await page.mouse.move(x + width / 2, y + height - 4);
  await page.mouse.down();
  await page.mouse.up();
  await page.getByRole("dialog", { name: "Search" }).waitFor({ timeout: 3000 });
});

test("a touch shows no hint", async () => {
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await read(create("Touch\n\ntext"));

  await button("More actions").tap();
  await page.getByRole("group", { name: "Note actions" }).waitFor();
  await page.getByRole("button", { name: "Edit", exact: false }).first().tap();
  await page.locator("[contenteditable=true]").waitFor();
  await button("List").tap();
  // Longer than a hint takes to come.
  await page.waitForTimeout(400);
  assert.equal(await page.getByRole("tooltip").count(), 0);
});
