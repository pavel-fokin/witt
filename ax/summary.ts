/**
 * Shows the runs of `runs.jsonl` by task, agent and build of witt: the median, and the least and the most. It does not know when
 * a task or its notes changed: remove `runs.jsonl` then.
 */
import { readFileSync } from "node:fs";
import { join } from "node:path";
import type { Row } from "./ax.ts";

const rows: Row[] = readFileSync(join(import.meta.dirname, "results", "runs.jsonl"), "utf8")
  .split("\n")
  .filter(Boolean)
  .map((line) => JSON.parse(line));

/** A run that ran out of time has no tokens. */
const spread = (values: (number | undefined)[]) => {
  const sorted = values.filter((value) => value !== undefined).sort((a, b) => a - b);
  if (sorted.length === 0) return "-";
  const middle = (sorted.length - 1) / 2;
  const median = (sorted[Math.floor(middle)] + sorted[Math.ceil(middle)]) / 2;
  return `${median} (${sorted[0]}–${sorted.at(-1)})`;
};

const agent = (row: Row) => `${row.agent} ${row.agentVersion}, ${row.model} ${row.effort}`;
const groups = Map.groupBy(rows, (row) => [row.task, agent(row), row.build].join(" | "));
console.table(
  [...groups.values()].map((runs) => ({
    task: runs[0].task,
    agent: agent(runs[0]),
    witt: `${runs[0].commit} ${runs[0].build}`,
    passed: `${runs.filter((run) => run.passed).length}/${runs.length}`,
    "timed out": runs.filter((run) => run.timedOut).length,
    calls: spread(runs.map((run) => run.calls)),
    failed: spread(runs.map((run) => run.failed)),
    printed: spread(runs.map((run) => run.printed)),
    "tokens in": spread(runs.map((run) => run.tokensIn)),
    "tokens out": spread(runs.map((run) => run.tokensOut)),
    seconds: spread(runs.map((run) => run.seconds)),
  })),
);
