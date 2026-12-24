/** What the tests of the review share: its parts on the page, and changes of a note by agents and by the person. */
import { cli, create, page, read } from "./helpers.ts";

/** A revision by an agent. */
export const agent = (id: string, content: string, reason = "") => cli(["write", id, ...(reason ? ["-m", reason] : [])], content);

export const counter = () => page.getByRole("button", { name: /^\d+ changes?\b/ });
export const panel = () => page.getByRole("complementary", { name: "Changes" });
export const position = () => panel().getByRole("status").textContent();
export const next = () => panel().getByRole("button", { name: "Next change" }).click();
export const close = () => panel().getByRole("button", { name: "Close changes" }).click();
export const reason = () => panel().locator("p").first().innerText();

/** What the counter shows once the page has settled, "" without one. */
export async function count() {
  await page.waitForLoadState("networkidle");
  return (await counter().count()) ? (await counter().innerText()).replace(/, new$/, "").trim() : "";
}

export const unread = async () => (await counter().getAttribute("data-unread")) !== null;

export const open = async () => {
  await counter().click();
  await panel().waitFor();
};

export const noAnchoring = () => page.addStyleTag({ content: "* { overflow-anchor: none !important }" });
export const paragraphs = (length: number, word = "line") => Array.from({ length }, (_, index) => `${word} ${index}`);

/** A note that was read here, and then changed by agents. */
export async function changed(before: string, ...after: (string | [string, string])[]) {
  const id = create(before);
  await read(id);
  for (const change of after) typeof change === "string" ? agent(id, change) : agent(id, ...change);
  await read(id);
  return id;
}

/** The old and the new text of each place, in the order of the text. */
export const places = () =>
  page.locator("article").evaluate((article) => {
    const result: { old: string; now: string }[] = [];
    for (const element of article.querySelectorAll<HTMLElement>("ins[data-place], del[data-place], [data-box][data-place]")) {
      const place = (result[Number(element.dataset.place)] ??= { old: "", now: "" });
      const side = element.closest("[data-old]") ? "old" : "now";
      place[side] += (place[side] && element.matches("del, [data-box]") ? " " : "") + element.textContent!.trim();
    }
    return result;
  });

/** The text of the note without what a review puts into it. */
export const current = () =>
  page.locator("article .note-text").evaluate((root) => {
    const copy = root.cloneNode(true) as Element;
    copy.querySelectorAll("[data-old]").forEach((element) => element.remove());
    return copy.textContent!.replace(/\s+/g, "");
  });

/** As on a return to the window, without the wait for the next poll. */
export const poll = () => page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
