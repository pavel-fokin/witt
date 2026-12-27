/** Stands in for `witt` in a test: runs the real one on the notes of the test, and records the call. */
import { spawnSync } from "node:child_process";
import { appendFileSync } from "node:fs";

const [witt, home, calls, ...args] = process.argv.slice(2);
const { status, stdout, stderr } = spawnSync(witt, args, {
  env: { ...process.env, WITT_HOME: home },
  stdio: ["inherit", "pipe", "pipe"],
  maxBuffer: Infinity,
});
appendFileSync(calls, JSON.stringify({ args, status, bytes: stdout.length + stderr.length }) + "\n");
// The reader can be gone, as with `| head -1`.
for (const stream of [process.stdout, process.stderr]) stream.on("error", () => {});
process.stdout.write(stdout);
process.stderr.write(stderr);
process.exitCode = status ?? 1;
