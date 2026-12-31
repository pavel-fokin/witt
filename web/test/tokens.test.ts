/** Checks in Chrome that the person gives a token to a program, sees what it did, and takes the token back. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { create, openPage, page, press, site, type } from "./helpers.ts";

const dialog = (name: string) => page.getByRole("dialog", { name });
const row = (name: string) => page.getByRole("main").getByRole("listitem").filter({ hasText: name });
const asProgram = (token: string, path: string, init?: RequestInit) =>
  fetch(`${site}/api${path}`, { ...init, headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" } });

async function make(name: string) {
  await page.getByRole("button", { name: "New token" }).click();
  await type(name);
  await press("Enter");
  const created = page.getByRole("region", { name: `Token ${name} created` });
  await created.waitFor();
  return (await created.locator("code").first().textContent())!;
}

test("a token is made, copied, used, seen in the history and revoked", async () => {
  const id = create("Changed by a program\n\nfirst");
  await page.goto(site);
  await page.getByRole("button", { name: "tester" }).click();
  await page.getByRole("link", { name: "Settings" }).click();
  await page.waitForURL(`${site}/settings/access`);
  assert.equal(await page.getByRole("group", { name: "Theme" }).isVisible(), false);
  await row("Server token").waitFor();

  const token = await make("claude");
  assert.match(token, /^witt_[A-Z2-7]{26}$/);
  await page.getByRole("region", { name: "Token claude created" }).getByText(`${site}/mcp`, { exact: true }).waitFor();
  await row("Never used").getByText("claude").waitFor();
  // The button to copy has the focus.
  await press("Enter");
  await page.getByText("Copied").waitFor();
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), token);

  // Neither Escape nor a load of the page's data takes the token away. That it works is seen without a reload.
  await press("Escape");
  const changed = await asProgram(token, `/notes/${id}`, { method: "PUT", body: JSON.stringify({ content: "Changed by a program\n\nsecond", reason: "Why not", revision: 1 }) });
  assert.equal(changed.status, 200);
  await row("Last used Today").getByText("claude").waitFor();
  assert.equal(await page.getByText(token).count(), 1);
  await page.getByRole("button", { name: "Done" }).click();
  assert.equal(await page.getByText(token).count(), 0);

  await page.goto(`${site}/notes/${id}/revisions`);
  await page.getByRole("navigation", { name: "Versions" }).getByRole("link", { name: "Why not" }).getByText("claude", { exact: true }).waitFor();

  await page.goto(`${site}/settings`);
  await page.waitForURL(`${site}/settings/access`);
  await page.getByRole("button", { name: /^Revoke claude/ }).click();
  await press("Enter"); // the focus is on Cancel
  await dialog("Revoke token").waitFor({ state: "hidden" });
  assert.equal((await asProgram(token, "/user")).status, 200);
  await page.getByRole("button", { name: /^Revoke claude/ }).click();
  await dialog("Revoke token").getByRole("button", { name: "Revoke" }).click();
  await row("claude").waitFor({ state: "detached" });
  assert.equal((await asProgram(token, "/user")).status, 401);
  assert.equal(await page.evaluate(() => document.activeElement?.textContent), "New token");
});

test("a name that cannot be is refused in the dialog, and one that is taken is not", async () => {
  await page.goto(`${site}/settings/access`);
  await page.getByRole("button", { name: "New token" }).click();
  await type("My Claude");
  await press("Enter");
  await dialog("New token").getByRole("alert").getByText("lowercase letters").waitFor();
  await press("Escape");

  const first = await make("codex");
  // Another would take its place on the page before it is copied.
  await page.getByRole("button", { name: "New token" }).click({ force: true });
  assert.equal(await dialog("New token").isVisible(), false);
  await page.getByRole("button", { name: "Done" }).click();
  const second = await make("codex");
  assert.notEqual(first, second);
  await row(`…${first.slice(-4)}`).waitFor();
  await row(`…${second.slice(-4)}`).waitFor();
});

test("an answer that comes after a cancel leaves the next dialog as it is", async () => {
  await page.goto(`${site}/settings/access`);
  let answer = () => {};
  const held = new Promise<void>((resolve) => (answer = resolve));
  await page.route("**/api/tokens", async (route) => {
    if (route.request().method() === "POST") await held;
    await route.continue();
  });
  const newToken = page.getByRole("button", { name: "New token" });
  await newToken.click();
  await type("late");
  await press("Enter");
  await press("Escape");
  await newToken.click();
  await type("next");
  answer();
  await page.locator("section[aria-label='Token late created']").waitFor();
  assert.equal(await dialog("New token").getByRole("textbox").inputValue(), "next");
});

test("a connected app is apart from the tokens, and its access is revoked", async () => {
  // Only a hosted server connects apps, and this one is local.
  const token = { id: "app", name: "chatgpt", hint: "WXYZ", createdAt: "2026-01-02T10:00:00Z", expiresAt: "2199-04-02T10:00:00Z" };
  const connected = [token];
  await page.route("**/api/tokens", (route) => route.fulfill({ json: { tokens: connected, server: false } }));
  await page.route("**/api/tokens/app", async (route) => {
    connected.pop();
    await route.fulfill({ status: 204 });
  });
  await page.goto(`${site}/settings/access`);
  await page.getByText("No tokens yet.").waitFor();
  await row("Access until April 2, 2199").getByText("ChatGPT", { exact: true }).waitFor();
  await page.getByRole("button", { name: /^Revoke ChatGPT, connected/ }).click();
  await dialog("Revoke access").getByRole("heading", { name: "Revoke “ChatGPT”?" }).waitFor();
  await dialog("Revoke access").getByText("The app loses access right away.").waitFor();
  await dialog("Revoke access").getByRole("button", { name: "Revoke" }).click();
  await page.getByRole("heading", { name: "Connected apps" }).waitFor({ state: "detached" });
});

test("on a phone nothing is wider than the screen", async () => {
  await openPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await page.goto(`${site}/settings/access`);
  await make("a-name-as-long-as-a-name-can-be-with-all-of-its-sixty-four-signs");
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390);
});
