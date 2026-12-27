/** The agents that do the tasks: the sets to choose from, and how each agent is run. */
import { execFileSync, spawnSync } from "node:child_process";
import { globSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

export type Agent = { agent: keyof typeof commands; model: string; effort: string };

const opus: Agent = { agent: "claude", model: "claude-opus-5-6", effort: "medium" };

/**
 * `just agents=compare ax` runs the set `compare`. The model and the effort are always named, so that the person's
 * settings do not change the result. An effort of the same name is not the same amount of work in another agent.
 */
export const sets: Record<string, Agent[]> = {
  default: [opus],
  compare: [opus, { agent: "codex", model: "gpt-6.2-sol", effort: "medium" }],
};

type Event = Record<string, any>;
type Command = {
  /** Has to leave out the person's instructions, plugins and memory: they can tell the agent about witt. */
  args: (prompt: string, model: string, effort: string) => string[];
  env?: (work: string) => Record<string, string>;
  /**
   * Finds the result in the events that the agent has printed. `error` is a failure such as no login or no limit left.
   * Every turn sends the whole conversation again, and each time counts in `tokensIn`, cached or not.
   */
  read: (events: Event[]) => { model?: string; answer?: string; error?: string; tokensIn?: number; tokensOut?: number };
};

const commands = {
  claude: {
    args: (prompt, model, effort) => [
      ...["-p", prompt, "--safe-mode", "--no-session-persistence", "--output-format", "stream-json", "--verbose"],
      ...["--permission-mode", "acceptEdits", "--allowedTools", "Bash", "--tools", "Bash,Read,Edit,Write"],
      ...["--model", model, "--effort", effort],
    ],
    read: (events) => {
      const result = events.find((event) => event.type === "result");
      if (!result) return {};
      const { input_tokens, cache_creation_input_tokens, cache_read_input_tokens, output_tokens } = result.usage;
      return {
        model: events.find((event) => event.type === "system" && event.subtype === "init")?.model,
        answer: result.result,
        error: result.is_error ? result.result || result.subtype || "unknown error" : undefined,
        tokensIn: input_tokens + cache_creation_input_tokens + cache_read_input_tokens,
        tokensOut: output_tokens,
      };
    },
  },
  codex: {
    args: (prompt, model, effort) => [
      ...["exec", prompt, "--json", "--ephemeral", "--skip-git-repo-check", "--ignore-user-config", "--ignore-rules"],
      ...["--disable", "plugins", "--disable", "apps", "--web-search", "disabled"],
      // It can write to the notes, as they are in the temporary folder.
      ...["--sandbox", "workspace-write", "--model", model, "--effort", effort],
    ],
    env: (work) => {
      // The login is there, and what else is there no option leaves out.
      const CODEX_HOME = process.env.CODEX_HOME ?? join(homedir(), ".codex");
      const own = globSync(["AGENTS*.md", "skills/[!.]*"], { cwd: CODEX_HOME });
      if (own.length > 0) throw new Error(`codex would read ${own.join(", ")} of ${CODEX_HOME}, move them away for the test`);
      // Another HOME hides the skills of ~/.agents.
      return { HOME: work, CODEX_HOME };
    },
    read: (events) => {
      const usage = events.find((event) => event.type === "turn.completed")?.usage;
      return {
        answer: events.findLast((event) => event.type === "item.completed" && event.item.type === "agent_message")?.item.text,
        error: events.find((event) => event.type === "turn.failed")?.error.message,
        tokensIn: usage?.input_tokens,
        tokensOut: usage?.output_tokens,
      };
    },
  },
} satisfies Record<string, Command>;

const minutes = 5;

/** Gives the agent the prompt in the folder `work`, and writes what it prints to `log`. */
export function run(
  { agent, model, effort }: Agent,
  prompt: string,
  { bin, home, work, log }: { bin: string; home: string; work: string; log: string },
) {
  const { args, env, read }: Command = commands[agent];
  const { HOME, USER, TMPDIR, PATH, LANG = "en_US.UTF-8" } = process.env;
  const agentVersion = execFileSync(agent, ["--version"], { encoding: "utf8" }).match(/\d[\w.-]*/)?.[0];
  const start = Date.now();
  const { stdout, stderr, error } = spawnSync(agent, args(prompt, model, effort), {
    cwd: work,
    // WITT_HOME keeps the person's notes safe if the agent finds another witt. ZDOTDIR keeps their .zshrc from putting it first.
    env: { HOME, USER, TMPDIR, LANG, SHELL: "/bin/zsh", ZDOTDIR: work, PATH: `${bin}:${PATH}`, WITT_HOME: home, ...env?.(work) },
    stdio: ["ignore", "pipe", "pipe"],
    encoding: "utf8",
    maxBuffer: Infinity,
    timeout: minutes * 60_000,
  });
  const seconds = Math.round((Date.now() - start) / 1000);
  writeFileSync(log, stdout ?? "");
  const timedOut = (error as NodeJS.ErrnoException | undefined)?.code === "ETIMEDOUT";
  if (error && !timedOut) throw error;
  // The last line can be cut off by the timeout.
  const result = read(stdout.split("\n").slice(0, -1).map((line) => JSON.parse(line)));
  // A failure of the agent says nothing about witt.
  if (!timedOut && (result.error || result.tokensIn === undefined)) throw new Error(`${agent} failed: ${result.error ?? stderr}`);
  const { answer = "", tokensIn, tokensOut } = result;
  return { agent, agentVersion, model: result.model ?? model, effort, answer, timedOut, tokensIn, tokensOut, seconds };
}
