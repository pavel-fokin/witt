# AI agent instructions

## Discussion

- A design idea from the user is a proposal, not an order. Give an
  opinion first: agree or not, why, and what makes it work.
- Propose the smallest change that solves the problem. Mention
  extensions only as "if needed later", with what would call for them.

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

If the work needs a choice the plan did not cover (a behaviour, a flag,
an interface), stop and name it before making it, not in the final
report.

## Git

Use conventional commit messages under 72 chars. Skip the body -- subject
line only. One commit per issue. Commit only the agreed issues: a doc
edit, a review fix, or anything else outside the set stays in the
working tree until the user asks.

Work happens on a branch. One branch per topic, not per step: the
commits of one agreed plan share a branch. Check which one is checked
out before the first commit - a status snapshot from the start of a
session can be stale - and switch to main before branching, never onto
another feature branch, so a PR carries only its own commits. Name a branch
`<type>/<branch-name>`, `type` one of `feat`, `fix`, `chore`, `docs`, `refactor`,
matching the issue's own kind. Merging into main is the user's call,
not the agent's - hand back a branch and stop there.
