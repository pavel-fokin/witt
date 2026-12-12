# witt

`witt` is a thinking environment for humans and AI.

It provides a persistent, shared space for capturing thoughts, organizing knowledge, developing ideas, applying thinking methods, and collaborating across agents and projects.

At its core, Witt consists of Markdown objects and a small set of tools for interacting with them.

Rather than imposing a predefined structure, `witt` allows knowledge, representations, and ways of working to evolve through use.

## Install

The CLI is one bash script. Put it on PATH:

```sh
ln -s "$PWD/bin/witt" ~/.local/bin/witt
```

The plugin brings the `witt` skill. In Claude Code:

```
/plugin marketplace add /path/to/witt
/plugin install witt@witt
```

## Use

```sh
echo "a thought" | witt create some-slug   # prints the id
witt get <id>
echo "a revised thought" | witt update <id> -m "why it changed"
witt search [query]
```

Notes live in `~/.witt/notes`, one markdown file each. Every change is
a git commit in `~/.witt`. Set `WITT_HOME` to use another place.
