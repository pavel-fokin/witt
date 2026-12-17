# witt

Shared notes for a person and their AI agents.

The aim is a thinking environment: a place where a person and AI form
and revise understanding over months, across projects. witt starts
from the smallest thing that might get there: markdown notes, their
history, and skills an agent can follow. It grows only where use
shows a need.

## Install

witt has two parts: the `witt` CLI, which keeps the notes, and a
plugin that teaches your agent to use it.

Install the CLI:

```sh
curl -fsSL https://raw.githubusercontent.com/pavel-fokin/witt/main/install.sh | sh
```

It puts `witt` in `~/.local/bin`.

Install the plugin into the agent you use.

Claude Code:

```sh
claude plugin marketplace add pavel-fokin/witt
claude plugin install witt@witt
```

Codex:

```sh
codex plugin marketplace add pavel-fokin/witt
codex plugin add witt@witt
```

Antigravity:

```sh
agy plugin install https://github.com/pavel-fokin/witt/tree/main/plugins/witt
```

Then ask your agent to save a thought to witt.

## Update

Run the install command again to update the CLI. To update the plugin:

```sh
claude plugin marketplace update witt && claude plugin update witt@witt
codex plugin marketplace upgrade witt && codex plugin add witt@witt
agy plugin install https://github.com/pavel-fokin/witt/tree/main/plugins/witt
```

Restart the agent to load the new version.

## Use

```sh
echo "a thought #idea" | witt create some-slug         # prints the id
witt read <id>                                         # --rev 1 for an old revision
witt history <id>                                      # revisions, when and why
echo "a revised thought #idea #witt" | witt update <id> -m "why it changed"
witt rename <id> new-slug                              # the id stays
witt search [--tags idea,witt] [query]
witt serve                                             # the notes in a browser, at http://127.0.0.1:8080
```

Tags organize notes. Write one anywhere in a note as `#idea`, and `search
--tags` lists the notes that have all the given tags. A note tagged
`skill` holds a procedure, such as how to build a decision tree, that an
agent follows when asked.

Notes live in a SQLite database, `~/.witt/witt.db`, with every revision
of them. To back them up, copy that file. Set `WITT_HOME` to use another
folder.

## Develop

Building needs Go, Node and [just](https://just.systems). `just install`
builds this checkout into `~/.local/bin`. `just dev` runs the server and
the web page with reload, on notes of its own in `.dev`; it also needs
`watchexec`. `just test` runs the tests.
