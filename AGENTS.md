# AI agent instructions

## Discussion

- A design idea from the user is a proposal, not an order. Give an
  opinion first: agree or not, why, and what makes it work.
- Propose the smallest change that solves the problem. Mention
  extensions only as "if needed later", with what would call for them.

## Project knowledge

The reasons behind witt are kept in witt, not in this repository. Before
discussing a change to how witt works, read them with the CLI:

- [witt: project](witt://notes/phybad) -- what witt is, its principles and where the rest is

A bug fix or a small change does not need this. If the notes cannot be
read, say so and go on.

## Workflow

Work goes in two stages. First discuss: what the problem is, what
changes and why, until the user agrees. Then do only what was agreed.
Reading files and running commands that change nothing belong to the
discussion. Anything that changes state (a file, a branch, an install,
a config) waits for the user's go-ahead.

Give the plan as a numbered list. Each item says what changes for the
person and why, in plain words, not internal shorthand. The go-ahead is
the person picking items ("do 1-3"). After a clarification, show the
updated list instead of asking again whether to start.

If the work makes a witt note incorrect or includes an important
decision, follow [Maintain witt project documentation](witt://notes/k00ayd)
and make the note update an item of the plan.

If the work needs a choice the plan did not cover (a behaviour, a flag,
an interface), stop and name it before making it, not in the final
report.

## Cleanup and review

When a meaningful piece of work is done, first simplify it, then review
it. Cleanup rewrites code, so a review before it checks code that will
be gone and misses what the cleanup broke. If the user asks for the
other order, say so before starting.

Run each step in a subagent, so it sees the change without the reasoning
that produced it. The main agent applies the fixes it agrees with and
skips any that would change agreed behaviour. Where the agent has a
built-in command for a step, use it: in Claude Code `/simplify`, then
`/code-review`; in Codex, a subagent given the simplify rules below,
then `/review`. A pass over the diff in the main conversation counts as
neither step. If subagents are not available, say so before doing the
step in the main conversation. Report what each step found and what was
fixed or skipped.

Match the simplify step to the size of the change. `/simplify` starts four
agents, which pays off for a large change: new structure, or many files
rewritten. For a small one, start a single subagent with the simplify rules
below. The review runs in full either way.

Writing and simplifying are separate steps: first make it work, then
make it simple, before the next piece of work builds on it. Do not
simplify in the middle of fixing a bug, or if nothing has changed since
the last cleanup. When simplifying:

- Touch only what this piece of work changed.
- Remove needless complexity, duplicates and temporary leftovers.
- Do not change behaviour or add anything new.
- Keep useful abstractions, decisions already made and anything whose
  purpose is unclear.
- If nothing gets clearly better, change nothing.

## Git

Use conventional commit messages under 72 chars. Skip the body -- subject
line only. One commit per agreed plan, made after cleanup and review,
not one per item or fix. Split only parts that are unrelated. Commit
only what was agreed: a doc edit, a review fix, or anything else outside
the plan stays in the working tree until the user asks.

Work happens on a branch. One branch per topic, not per step: the
commits of one agreed plan share a branch. Check which one is checked
out before the first commit - a status snapshot from the start of a
session can be stale - and switch to main before branching, never onto
another feature branch, so a PR carries only its own commits. Name a branch
`<type>/<branch-name>`, `type` one of `feat`, `fix`, `chore`, `docs`, `refactor`,
matching the issue's own kind. Merging into main is the user's call,
not the agent's - hand back a branch and stop there.
