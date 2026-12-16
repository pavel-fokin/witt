# witt CLI contract

What the `witt` command does, whatever it is written in.
`cmd/witt/cli_test.go` checks it. How messages are worded is up to the
implementation.

## Commands

```
witt create [slug] [-m reason] [--tags a,b] < content   # prints the new id
witt read <id> [--rev n]                                # prints the note
witt history <id>                                       # revision, time, reason
witt update <id> [-m reason] [--tags a,b] < content     # prints the id
witt rename <id> <slug> [-m reason]                     # prints the id
witt search [--tags a,b] [query]                        # id, title, tags
witt serve [--addr host:port]                           # notes in a browser
witt help | -h | --help
```

Options may come before or after the arguments.

A command that fails exits non-zero, says why on stderr and leaves the
notes as they were. Unknown commands, unknown options, missing and extra
arguments are errors. So is `witt` alone, which shows the usage.

## Storage

- Notes are in the SQLite database `$WITT_HOME/witt.db`. `WITT_HOME` is
  `~/.witt` by default. The folder and the database are made when first
  needed. `internal/db/schema.sql` has the tables.
- The notes belong to the user `local`, the only one.
- A new id is 6 random characters of `0-9` and `a-z` without `i`, `l`,
  `o` and `u`, not used by another note. An id is found only exactly as
  it is written.
- A slug is lowercase a-z, 0-9 and `-`, at most 40 characters. Any other
  run of characters becomes one `-`, with none at the ends. A note may
  have no slug.
- No two notes have the same slug. `create` and `rename` refuse a taken
  one and give the id of the note that has it.
- Commands that run at the same time wait for each other.

## Notes

`read` prints a note as YAML frontmatter between two `---` lines, then
the content:

```
---
id: 7k3mx9
tags: [idea, witt]
---

# Title
```

- Without tags there is no `tags` line.
- The title is the first non-blank line of the content, without its
  leading `#`s.

## Content

- `create` and `update` read the content from stdin. Blank lines around
  it are dropped. No content, or a terminal as stdin, is an error.
- Frontmatter with an id at the start of the input is dropped, so the
  output of `read` can be passed to `update`. A leading `---` block
  without an id, one that is never closed or one that is not valid YAML
  is content.
- `update` replaces the whole content.

## Tags

- `--tags` takes a comma-separated list. Tags are trimmed, lowercased
  and kept once each, in the order given. A tag is made of a-z, 0-9 and
  `-` and does not start with `-`; anything else is an error.
- On `update`, `--tags` replaces the tags, `--tags ""` removes them, and
  without `--tags` they stay.

## Rename

`rename` changes the slug, not the id or the content, and does not move
the note in the `search` order. It is an error if the slug comes out
empty or another note has it.

## Search

- Prints one line per note: id, title and tags, separated by tabs, tags
  joined by commas. Most recently updated first.
- The query is a piece of text to find anywhere in the note, not a
  pattern. Several words are joined by spaces. Case does not matter in
  any alphabet or locale.
- `--tags` keeps the notes that have all of the tags.
- Finding nothing is not an error.

## Revisions

- Every create, update and rename records a revision of the note: its
  whole content, slug and tags, the time, and the reason given by `-m`.
  A command that changes nothing records none.
- Revisions of a note are numbered from 1. They never change. A revision
  also records its `source`: `cli`, `web`, or unknown for revisions made
  before it was recorded. `history` does not print it.
- `history` prints one line per revision: its number, the time in UTC
  such as `2026-12-16T10:15:30Z`, and the reason, separated by tabs. The
  newest comes first. The reason is empty if there was none.
- `read --rev n` prints the note as it was in revision `n`, with the tags
  it had. A number that the note does not have is an error.
- To bring an old revision back, pass it to `update`. That makes a new
  revision. The tags stay as they are unless `--tags` is given.

## Serve

`witt serve [--addr host:port]` shows the notes in a web page and gives
the page a JSON API under `/api`. It prints `witt is at http://...` with
the address to open, and runs until interrupted with Ctrl-C or SIGTERM.

- The default address is `127.0.0.1:8080`, which only this computer can
  reach. A port of 0 picks a free one, and the printed address has it.
  For an address such as `0.0.0.0` that means any, the printed address
  uses `localhost`.
- There is no password. For an address that is not loopback, `serve`
  warns on stderr that anyone on the network can read and change the
  notes.
- A request is refused unless its `Host` is `localhost` or an IP address.
  This keeps a page of another site from using the server through a name
  that it controls. Writes from another origin are refused too.
- Revisions made through the page have the source `web`.
