/** What the tests of the panel, the list and the search share: the parts of the page, and notes with tags. */
import { create, openPage, page, press } from "./helpers.ts";

export const phone = () => openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
export const desktop = (width = 1100) => openPage({ viewport: { width, height: 760 } });
export const button = () => page.getByRole("button", { name: "Panel", exact: true });
export const dialog = () => page.getByRole("dialog", { name: "Panel" });
export const places = () => page.getByRole("navigation", { name: "Places" });
export const heading = (name: string) => page.getByRole("heading", { name, exact: true });
/** A row of the panel that leads to a list. */
export const place = (name: string) => places().getByRole("button", { name: new RegExp(`^${name}\\b`) });
/** The way to the page of all tags. */
export const tagsPlace = () => places().getByRole("link", { name: /^Tags/ });
/** A row of that page. */
export const tag = (name: string) => page.locator("main").getByRole("link", { name: new RegExp(`^#?${name} ?\\d+ notes?$`) });
/** Goes to the list of a tag from the panel, which is open. */
export const openTag = async (name: string) => {
  await tagsPlace().click();
  await tag(name).click();
};
export const chips = () => page.getByRole("group", { name: "Narrow by tag" });
export const chip = (name: string | RegExp) => chips().getByRole("button", { name });
export const offered = () => chips().getByRole("button").evaluateAll((buttons) => buttons.map((b) => b.firstElementChild!.textContent));
export const shortcut = () => press(process.platform === "darwin" ? "Meta+Backslash" : "Control+Backslash");
export const focused = () => page.evaluate(() => document.activeElement?.getAttribute("aria-label") ?? document.activeElement?.textContent);

export const focusIs = (name: string) =>
  page.waitForFunction((name) => (document.activeElement?.getAttribute("aria-label") ?? document.activeElement?.textContent) === name, name);

/** The way back to a note, or to the list by its name. */
export const back = (to = "All notes") => page.getByRole("link", { name: `Back to ${to}`, exact: true });

/** Until the docked panel has stopped moving. */
export const settled = () => page.waitForFunction(() => document.querySelector(".panel-dock")!.getAnimations().length === 0);

export const scrolled = () => page.evaluate(() => window.scrollY);
export const boxOf = async (element: ReturnType<typeof button>) => (await element.boundingBox())!;

/** Notes with these tags, each `count` times. */
export const fill = (groups: [count: number, tags: string][]) =>
  groups.flatMap(([count, tags]) => Array.from({ length: count }, (_, i) => create(`${tags} ${i}\n\n${tags.split(" ").map((t) => `#${t}`).join(" ")}`)));
