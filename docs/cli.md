# witt CLI contract

What the `witt` command does, whatever it is written in.
`cmd/witt/cli_test.go` checks it. How messages are worded is up to the
implementation.

## Commands

```
witt create [slug] [-m reason] < content                # prints the new id
witt read <id> [--rev n]                                # prints the note
witt history <id>                                       # revision, time, reason
witt update <id> [-m reason] < content                  # prints the id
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
- The first command of a new witt brings an old database up to date. From
  version 2, which kept tags apart from the content, it writes them as the
  last line of every note and every revision, and leaves the database as
  it was in `witt.db.v2`. If it cannot make that copy, nothing changes.
  An older witt refuses the new database. Restart a `witt serve` that was
  running: it would go on writing tags the old way.

## Notes

`read` prints a note as YAML frontmatter between two `---` lines, then
the content:

```
---
id: 7k3mx9
---

# Title

#idea #witt
```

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

- A tag is written in the content as `#tag`, anywhere in it. It is made of
  letters of any alphabet, digits and `-`, has at least one letter and
  does not start with `-`. So `#123` is not a tag, and `#a_b` is not one
  either.
- The `#` comes after a space, `(` or `[`, or first in a line, a table
  cell or bold text, or after code or a link. Code, headings' own `#`s and links'
  addresses are not tags. An escaped `\#tag` reads the same as `#tag`, so it is one: put a
  word that is not meant as a tag in backticks.
- Tags are lowercased and kept once each, in the order of the content. To
  change them, change the content.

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
- `--tags` takes a comma-separated list, without `#`, and keeps the notes
  that have all of the tags. Case does not matter. Something that cannot
  be a tag is an error.
- Finding nothing is not an error.

## Revisions

- Every create, update and rename records a revision of the note: its
  whole content, slug and tags, the time, and the reason given by `-m`.
  A command that changes nothing records none.
- Revisions of a note are numbered from 1. They never change, except that
  the tags of old ones were moved into their content. A revision
  also records its `source`: `cli`, `web`, `api` (a program with the
  API token, see `api.md`), or unknown for revisions made before it was
  recorded. `history` does not print it.
- `history` prints one line per revision: its number, the time in UTC
  such as `2026-12-16T10:15:30Z`, and the reason, separated by tabs. The
  newest comes first. The reason is empty if there was none.
- `read --rev n` prints the note as it was in revision `n`. A number that
  the note does not have is an error.
- To bring an old revision back, pass it to `update`. That makes a new
  revision.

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
- `docs/api.md` describes the API, and the settings for hosting with a
  sign-in and an API token.
