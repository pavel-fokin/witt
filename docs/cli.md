# witt CLI contract

What the `witt` command does, whatever it is written in.
`cmd/witt/cli_test.go` checks it. How a note is found, how files are
written and how messages are worded is up to the implementation.

## Commands

```
witt create [slug] [-m reason] [--tags a,b] < content   # prints the new id
witt read <id>                                          # prints the note's file
witt update <id> [-m reason] [--tags a,b] < content     # prints the id
witt rename <id> <slug> [-m reason]                     # prints the id
witt search [--tags a,b] [query]                        # id, title, tags
witt help | -h | --help
```

Options may come before or after the arguments.

A command that fails exits non-zero, says why on stderr and leaves the
notes as they were. Unknown commands, unknown options, missing and extra
arguments are errors. So is `witt` alone, which shows the usage.

## Storage

- Notes are the regular `*.md` files directly in `$WITT_HOME/notes`,
  except those whose name starts with a dot. `WITT_HOME` is `~/.witt` by
  default. The folder and its git repository are made when first needed.
- witt names a file `<slug>.md`, or `<id>.md` without a slug.
- If another file has the name, `create` and `rename` fail and give the
  id of the note in it.
- A new id is 5 characters of a-z and 0-9, not used by another note.
- A slug is lowercase a-z, 0-9 and `-`, at most 40 characters. Any other
  run of characters becomes one `-`, with none at the ends.

The person may add, edit and rename files by hand. Every note `search`
lists can be read, updated and renamed by the id it shows.

## Notes

A note is optional YAML frontmatter between two `---` lines, then the
content:

```
---
id: k3f9x
tags: [idea, witt]
---

# Title
```

- The id comes from the frontmatter, or is the file name without `.md`
  if there is none. It is text as written: `00123` stays `00123`.
- Tags may be written `[a, b]` or as a YAML list, one `- a` per line.
  witt writes them as `tags: [a, b]`.
- The title is the first non-blank line of the content, without its
  leading `#`s.
- An opening `---` that is never closed is content, not frontmatter.
- Lines may end with CRLF.
- A note whose frontmatter is not valid YAML does not stop commands on
  the other notes.

witt writes the frontmatter. When it changes a note, the id is in the
frontmatter afterwards, and fields it does not know keep their values.

## Content

- `create` and `update` read the content from stdin. Blank lines around
  it are dropped. No content, or a terminal as stdin, is an error.
- Frontmatter with an id at the start of the input is dropped, so the
  output of `read` can be passed to `update`. A leading `---` block
  without an id is content.
- `update` replaces the whole content.

## Tags

- `--tags` takes a comma-separated list. Tags are trimmed, lowercased
  and kept once each, in the order given. A tag is made of a-z, 0-9 and
  `-` and does not start with `-`; anything else is an error.
- On `update`, `--tags` replaces the tags, `--tags ""` removes them, and
  without `--tags` they stay.

## Rename

`rename` changes the slug, which is the file name, not the id or the
content, and does not move the note in the `search` order. It is an error
if the slug comes out empty or another file has the name.

## Search

- Prints one line per note: id, title and tags, separated by tabs, tags
  joined by commas. Most recently modified first.
- The query is a piece of text to find anywhere in the note, not a
  pattern. Several words are joined by spaces. Case does not matter in
  any alphabet or locale.
- `--tags` keeps the notes that have all of the tags.
- Finding nothing is not an error.

## History

- Every create, update and rename is one git commit in `$WITT_HOME`,
  holding only changes under `notes/`. A command that changes nothing
  makes no commit.
- The message is `<command> <id>: <reason>`, or `<command> <id> <slug>`
  without a reason, or `<command> <id>` without a slug either.
- Edits made by hand are committed first, on their own, as
  `sync: edits made outside witt`.
- Commits work without a git identity, as `witt <witt@localhost>`, and
  are not signed. A configured identity is used.
