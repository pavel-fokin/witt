/** Gives an agent a task on notes that are thrown away, and records how it went. */
import { execFileSync, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { appendFileSync, copyFileSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { test, type TestContext } from "node:test";
import { run, sets, type Agent } from "./agents.ts";

const root = join(import.meta.dirname, "..");
const results = join(import.meta.dirname, "results");
const set = process.env.AX_AGENTS ?? "default";
if (!Object.hasOwn(sets, set)) throw new Error(`no set of agents "${set}", there are: ${Object.keys(sets).join(", ")}`);
/** How many times each agent does each task. */
const runs = Number(process.env.AX_RUNS ?? 1);
if (!Number.isInteger(runs) || runs < 1) throw new Error("the number of runs comes first, as in `just ax 5 change-line`");

/** What the agent is told about witt, as a line in the instructions of a project would. */
const purpose = "Notes about the project and personal notes are in witt, a command in the terminal. `witt help` shows how to use it.";

/** The content of each note by its name, or by its id if the agent made it. */
type Notes = Record<string, string>;
type Call = { args: string[]; status: number | null; bytes: number };
type World = {
  /** The notes before the agent. */
  before: Notes;
  notes: () => Notes;
  /** The address of a note of `notes/`, as a person copies it. */
  link: (name: string) => string;
  /** Gives the agent the request and returns its answer. */
  ask: (request: string) => string;
};

/** Runs `check` as a test with the notes of `notes/`. A run is recorded whether or not it passes. */
export function task(name: string, check: (world: World) => void) {
  for (let i = 0; i < runs; i++) {
    for (const agent of sets[set]) test(`${name}, ${agent.model} ${agent.effort}`, (t) => attempt(name, agent, check, t));
  }
}

function attempt(name: string, agent: Agent, check: (world: World) => void, t: TestContext) {
  const temp = mkdtempSync(join(tmpdir(), "witt-ax-"));
  t.after(() => rmSync(temp, { recursive: true, force: true }));
  const saved = join(results, `${new Date().toISOString().replaceAll(":", "-")} ${t.name}`);
  mkdirSync(saved, { recursive: true });
  const [bin, home, user, work] = ["bin", "home", "user", "work"].map((folder) => join(temp, folder));
  for (const folder of [bin, home, user, work]) mkdirSync(folder);
  const real = join(temp, "witt");
  // The same code and built page give the same binary, so its hash tells apart versions that are not committed.
  execFileSync("go", ["build", "-trimpath", "-buildvcs=false", "-o", real, "./cmd/witt"], { cwd: root, stdio: "inherit" });
  const commit = execFileSync("git", ["describe", "--always", "--dirty"], { cwd: root, encoding: "utf8" }).trim();
  const build = createHash("sha256").update(readFileSync(real)).digest("hex").slice(0, 8);
  // The agent can look into the wrapper, so nothing in it leads to this repository.
  const [wrapper, calls] = [join(temp, "wrapper.ts"), join(temp, "calls.jsonl")];
  copyFileSync(join(import.meta.dirname, "wrapper.ts"), wrapper);
  writeFileSync(calls, "");
  const wrapped = [process.execPath, wrapper, real, home, calls];
  writeFileSync(join(bin, "witt"), `#!/bin/sh\nexec ${wrapped.map((part) => `'${part}'`).join(" ")} "$@"\n`, { mode: 0o755 });

  const witt = (args: string[], input?: string) =>
    execFileSync(real, args, { env: { PATH: process.env.PATH, HOME: home, WITT_HOME: home }, input, encoding: "utf8" }).trim();
  const names = new Map<string, string>();
  for (const file of readdirSync(join(import.meta.dirname, "notes"))) {
    names.set(witt(["create"], readFileSync(join(import.meta.dirname, "notes", file), "utf8")), basename(file, ".md"));
  }
  const notes = (): Notes =>
    Object.fromEntries(
      witt(["search"])
        .split("\n")
        .map((line) => line.split("\t")[0])
        .map((id) => [names.get(id) ?? id, witt(["read", id]).replace(/^---\n.*?\n---\n\n/s, "")]),
    );

  const link = (name: string) => {
    const [id] = [...names].find(([, file]) => file === name)!;
    return `witt://notes/${id}`;
  };

  const before = notes();
  let report: ReturnType<typeof run> | undefined;
  const ask = (request: string) => {
    report = run(agent, `${purpose}\n\n${request}`, { bin, home, user, work, log: join(saved, "log.jsonl") });
    if (report.timedOut) throw new Error(`the agent did not finish in ${report.seconds} seconds`);
    if (!readFileSync(calls, "utf8")) throw new Error("the agent did not call the witt of the test");
    return report.answer;
  };
  let passed = false;
  try {
    check({ before, notes, link, ask });
    passed = true;
  } finally {
    copyFileSync(calls, join(saved, "calls.jsonl"));
    if (report) record({ task: name, commit, build, passed }, report, saved, before, notes());
  }
}

/** A line of `runs.jsonl`. */
export type Row = ReturnType<typeof record>;

/** Adds the run to `runs.jsonl` and shows it. */
function record(
  attempt: { task: string; commit: string; build: string; passed: boolean },
  { answer, ...measured }: ReturnType<typeof run>,
  saved: string,
  before: Notes,
  after: Notes,
) {
  const calls: Call[] = readFileSync(join(saved, "calls.jsonl"), "utf8").split("\n").filter(Boolean).map((line) => JSON.parse(line));
  const row = {
    time: new Date().toISOString(),
    ...attempt,
    calls: calls.length,
    failed: calls.filter((call) => call.status !== 0).length,
    // What witt printed. The agent can see less of it, as after a grep.
    printed: calls.reduce((sum, call) => sum + call.bytes, 0),
    ...measured,
  };
  appendFileSync(join(results, "runs.jsonl"), JSON.stringify(row) + "\n");

  for (const [folder, notes] of Object.entries({ before, after })) {
    mkdirSync(join(saved, folder));
    for (const [note, content] of Object.entries(notes)) writeFileSync(join(saved, folder, `${note}.md`), content + "\n");
  }
  const changes = spawnSync("diff", ["-ruN", "before", "after"], { cwd: saved, encoding: "utf8" }).stdout;
  console.log(
    [
      `\n${row.passed ? "✓" : "✗"} ${row.task} (${row.agent} ${row.agentVersion}, ${row.model} ${row.effort}, witt ${row.commit} ${row.build})`,
      ...calls.map(({ args, status, bytes }) => `  ${status === 0 ? " " : "✗"} witt ${args.join(" ")}  ${bytes} B`),
      `  calls ${row.calls}, failed ${row.failed}, printed ${row.printed} B, tokens ${row.tokensIn} in ${row.tokensOut} out, ${row.seconds} s`,
      `\n${answer}`,
      changes && `\n${changes}`,
      `log: ${saved}`,
    ].join("\n"),
  );
  return row;
}
