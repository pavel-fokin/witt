# witt

`witt` is a thinking environment for humans and AI.

It provides a persistent, shared space for capturing thoughts, organizing knowledge, developing ideas, applying thinking methods, and collaborating across agents and projects.

At its core, Witt consists of Markdown objects and a small set of tools for interacting with them.

Rather than imposing a predefined structure, `witt` allows knowledge, representations, and ways of working to evolve through use.

## Install

witt has two parts: the `witt` CLI, which keeps the notes, and a
plugin that teaches your agent to use it.

Install the CLI:

```sh
curl -fsSL https://raw.githubusercontent.com/pavel-fokin/witt/main/install.sh | sh
```

It puts `witt` in `~/.local/bin` and needs bash and git.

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
echo "a thought" | witt create some-slug --tags idea   # prints the id
witt get <id>
echo "a revised thought" | witt update <id> -m "why it changed"
witt update <id> --tags idea,witt </dev/null           # retag only
witt search [--tags idea,witt] [query]
```

Tags organize notes: `search --tags` lists the notes that have all the
given tags. A note tagged `method` holds a procedure, such as how to
build a decision tree, that an agent follows when asked.

Notes live in `~/.witt/notes`, one markdown file each. Every change is
a git commit in `~/.witt`. Set `WITT_HOME` to use another place.
