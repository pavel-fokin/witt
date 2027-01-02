/** A hosted witt for the tests, where several people have accounts, in a folder that is thrown away. */
import assert from "node:assert/strict";
import { spawn, type ChildProcess } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer, request } from "node:http";
import { createServer as createSocket, type AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, afterEach, before } from "node:test";
import type { BrowserContext, Page } from "playwright-core";
import { addressOf, newContext, stop, witt } from "./helpers.ts";

const host = "witt.example.com";
const home = mkdtempSync(join(tmpdir(), "witt-hosted-"));
let server: ChildProcess;
export let site: string;
const contexts: BrowserContext[] = [];
const errors: Error[] = [];

const freePort = async () => {
  const socket = createSocket().listen(0, "127.0.0.1");
  await once(socket, "listening");
  const { port } = socket.address() as AddressInfo;
  socket.close();
  return port;
};

/** In place of the proxy before a hosted server, which serves only its own name. To the browser it is localhost, which may have Secure cookies without HTTPS. */
const proxy = (port: number) =>
  createServer((incoming, outgoing) => {
    const sent = request({ port, host: "127.0.0.1", path: incoming.url, method: incoming.method, headers: { ...incoming.headers, host } }, (answer) => {
      outgoing.writeHead(answer.statusCode!, answer.headers);
      answer.pipe(outgoing);
    });
    sent.on("error", () => outgoing.destroy());
    incoming.pipe(sent);
  });

let front: ReturnType<typeof proxy>;

before(async () => {
  const port = await freePort();
  server = spawn(witt, ["serve", "--addr", `127.0.0.1:${port}`], { env: { PATH: process.env.PATH, HOME: home, WITT_HOME: home, WITT_PUBLIC_HOST: host }, stdio: ["ignore", "pipe", "inherit"] });
  await addressOf(server);
  front = proxy(port).listen(0, "localhost");
  await once(front, "listening");
  site = `http://localhost:${(front.address() as AddressInfo).port}`;
});

after(async () => {
  front?.close();
  front?.closeAllConnections();
  await stop(server);
  rmSync(home, { recursive: true, force: true });
});

afterEach(async () => {
  await Promise.all(contexts.splice(0).map((context) => context.close()));
  assert.deepEqual(errors.splice(0), []);
});

/** The page of somebody with a browser of their own, and without an account yet. */
export async function visitor(): Promise<Page> {
  const context = await newContext();
  contexts.push(context);
  context.setDefaultTimeout(10_000);
  const page = await context.newPage();
  page.on("pageerror", (error) => errors.push(error));
  return page;
}

export async function signUp(page: Page, username: string) {
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill("a password of the tests");
  await page.getByRole("button", { name: "Create account" }).click();
}

/** The page of somebody with a new account. */
export async function person(username: string): Promise<Page> {
  const page = await visitor();
  await page.goto(`${site}/signup`);
  await signUp(page, username);
  await page.waitForURL(`${site}/`);
  return page;
}

/** Sends a request as the person whose page it is. */
export const ask = <T>(page: Page, method: string, path: string, body?: unknown): Promise<T> =>
  page.evaluate(
    async ([method, path, body]) => {
      const response = await fetch(`/api${path}`, { method, body, headers: body ? { "Content-Type": "application/json" } : undefined });
      if (!response.ok) throw new Error(`${method} ${path}: ${response.status} ${await response.text()}`);
      return response.status === 204 ? null : response.json();
    },
    [method, path, body === undefined ? undefined : JSON.stringify(body)] as const,
  ) as Promise<T>;
