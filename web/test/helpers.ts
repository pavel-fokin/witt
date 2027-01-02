/** What the tests of the page share: a server and Chrome, with notes in a folder that is thrown away, and what a person does with a note. */
import assert from "node:assert/strict";
import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { after, afterEach, before, beforeEach } from "node:test";
import { chromium, type Browser, type BrowserContextOptions, type Page } from "playwright-core";

const home = mkdtempSync(join(tmpdir(), "witt-web-"));
export const witt = join(home, "witt");
// Without the WITT_* of the person, which can make the server a hosted one.
const env = { PATH: process.env.PATH, HOME: home, WITT_HOME: home };
/** The token of the API of the server, for what a program does. */
export const apiToken = "a-token-of-the-api-for-the-tests";

let server: ChildProcess | undefined;
export let site: string;
/** The id of the person. */
let user: string;
let browser: Browser | undefined;
// The session of the person who signed up, which every page carries.
let session: { name: string; value: string };
export let page: Page;
let errors: Error[];

// `after` does not run when the tests are interrupted.
for (const signal of ["SIGINT", "SIGTERM"] as const) {
  process.once(signal, () => {
    server?.kill();
    rmSync(home, { recursive: true, force: true });
    process.exit(1);
  });
}

/** Waits until a server that has just been started says where it is. */
export async function addressOf(started: ChildProcess): Promise<string> {
  const [line] = await Promise.race([
    once(createInterface(started.stdout!), "line"),
    once(started, "exit").then(([code]) => Promise.reject(new Error(`witt serve exited with ${code}`))),
  ]);
  return line.replace("witt is at ", "");
}

export async function stop(started?: ChildProcess) {
  if (started?.exitCode !== null) return;

  const exit = once(started, "exit");
  started.kill();
  await exit;
}

before(async () => {
  execFileSync("go", ["build", "-o", witt, "./cmd/witt"], { cwd: join(import.meta.dirname, "../.."), stdio: "inherit" });
  server = spawn(witt, ["serve", "--addr", "127.0.0.1:0"], { env: { ...env, WITT_API_TOKEN: apiToken }, stdio: ["ignore", "pipe", "inherit"] });
  site = await addressOf(server);
  // The sign-up comes from loopback, so it claims the user that holds the notes made with the CLI.
  const signedUp = await fetch(`${site}/signup`, {
    method: "POST",
    body: new URLSearchParams({ username: "tester", password: "a password of the tests" }),
    redirect: "manual",
  });
  const [pair] = signedUp.headers.getSetCookie()[0]?.split(";") ?? [];
  assert.ok(pair?.startsWith("witt_session="), `sign-up gave no session: ${signedUp.status}`);
  session = { name: "witt_session", value: pair.slice("witt_session=".length) };
  const answer = await fetch(`${site}/api/user`, { headers: { Authorization: `Bearer ${apiToken}` } });
  ({ id: user } = (await answer.json()) as { id: string });
  browser = await chromium.launch({ channel: "chrome" });
});

after(async () => {
  await browser?.close();
  await stop(server);
  rmSync(home, { recursive: true, force: true });
});

beforeEach(async () => {
  errors = [];
  await openPage({ permissions: ["clipboard-read", "clipboard-write"] });
});

afterEach(async () => {
  await page.context().close();
  assert.deepEqual(errors, []);
});

/** A browser of somebody else, whom no page here knows yet. */
export const newContext = () => browser!.newContext({ permissions: ["clipboard-read", "clipboard-write"] });

/** Makes `page` a new one, such as that of a phone. */
export async function openPage(options: BrowserContextOptions) {
  await page?.context().close();
  const context = await browser!.newContext(options);
  context.setDefaultTimeout(10_000);
  await context.addCookies([{ ...session, url: site }]);
  page = await context.newPage();
  page.on("pageerror", (error) => errors.push(error));
}

/** `agent` is the name under which an agent runs the command. */
export const cli = (args: string[], input?: string, agent?: string) =>
  execFileSync(witt, args, { env: { ...env, AI_AGENT: agent }, input, encoding: "utf8" }).trim();
export const create = (content: string) => cli(["create"], content);
export const contentOf = (id: string) => cli(["read", id]).replace(/^---\nid: .*\n---\n\n/, "");

export const read = async (id: string) => {
  await page.goto(`${site}/notes/${id}`);
  await page.locator("article .note-text").waitFor();
};

/** Opens the note with the caret at the end of its text. */
export const edit = async (id: string) => {
  await read(id);
  await press("e");
  await text().waitFor();
  await toEnd();
};

export const toEnd = () => press(process.platform === "darwin" ? "Meta+ArrowDown" : "Control+End");
export const type = (typed: string) => page.keyboard.type(typed);
export const press = (key: string) => page.keyboard.press(key);

export const done = async () => {
  await page.getByRole("button", { name: "Done" }).click();
  await page.locator("article .note-text").waitFor();
};

/** The key in the storage of the browser for what the page keeps of the person. */
export const ownKey = (key: string) => `${user}/${key}`;

/** What the browser keeps of an unsaved edit of a note, null without one. */
export const draftOf = (id: string) => page.evaluate((key) => localStorage.getItem(key), ownKey(`draft:${id}`));
export const putDraft = (id: string, draft: string) => page.evaluate(([key, draft]) => localStorage.setItem(key, draft), [ownKey(`draft:${id}`), draft]);

export const text = () => page.locator("[contenteditable=true]");

/** Selects from the start of the first text to the end of the last one. */
export const select = (first: string, last = first) =>
  text().evaluate(
    (box, [from, to]) => {
      const find = (words: string) => {
        const walker = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
        while (walker.nextNode()) if (walker.currentNode.textContent!.includes(words)) return walker.currentNode as Text;
        throw new Error(words);
      };
      const start = find(from);
      const end = find(to);
      getSelection()!.setBaseAndExtent(start, start.data.indexOf(from), end, end.data.indexOf(to) + to.length);
    },
    [first, last],
  );

/** A point on the first line of the current text that has the word, before its third letter or the one at `offset`. */
export const onWord = (word: string, old = false, offset = 2) =>
  page.evaluate(
    ({ word, old, offset }) => {
      const walker = document.createTreeWalker(document.querySelector("article")!, NodeFilter.SHOW_TEXT);
      while (walker.nextNode()) {
        const node = walker.currentNode as Text;
        const index = node.data.indexOf(word);
        if (index === -1 || !!node.parentElement!.closest("[data-old]") !== old) continue;

        const range = new Range();
        range.setStart(node, index + offset);
        range.setEnd(node, index + offset + 1);
        const { x, y, width, height } = range.getBoundingClientRect();
        return { x: x + width / 4, y: y + height / 2 };
      }
      throw new Error(`No ${word}`);
    },
    { word, old, offset },
  );
