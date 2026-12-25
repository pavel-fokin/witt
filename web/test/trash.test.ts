/** Checks in Chrome that the person deletes and restores notes, as a person sees it. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { create, page, read, site } from "./helpers.ts";

const remove = async () => {
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("button", { name: "Delete" }).click();
};
const dialog = () => page.getByRole("dialog", { name: "Delete this note?" });

test("a note is deleted after a confirmation, listed in the trash and restored", async () => {
  const id = create("Thrown away\n\ntext");
  await read(id);
  await remove();
  await dialog().getByRole("button", { name: "Cancel" }).click();
  await read(id);
  assert.equal(await dialog().isVisible(), false);

  await remove();
  await dialog().getByRole("button", { name: "Delete" }).click();
  await page.waitForURL(`${site}/`);
  await page.getByRole("link", { name: "Recently deleted" }).click();
  await page.getByRole("heading", { name: "Recently deleted" }).waitFor();
  const deleted = page.getByRole("main").getByRole("listitem").filter({ hasText: "Thrown away" });
  await deleted.getByRole("button", { name: "Restore" }).click();
  await deleted.waitFor({ state: "detached" });
  await read(id);
});
