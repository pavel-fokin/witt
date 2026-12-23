# witt CLI contract

What the `witt` command does, whatever it is written in.
`cmd/witt/cli_test.go` checks it. How messages are worded is up to the
implementation.

## Commands

```
witt create [-m reason] < content                       # prints the new id
witt read <id> [--rev n]                                # prints the note
witt history <id>                                       # revision, time, reason
witt write <id> [-m reason] < content                  # prints the id
witt patch <id> [-m reason] < edits.json                # prints the patch result
witt search [--tags a,b] [query]                        # id, title, tags
witt export <file.zip>                                  # saves the notes to a file
witt import <file.zip>                                  # adds the notes of the file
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
- Every note belongs to a user. The CLI acts as the installation's user,
  made as `local` the first time and renamed when someone signs up on
  this computer (see Serve). A user's ids are their own: two users may
  have the same one.
- A new id is 6 random characters of `0-9` and `a-z` without `i`, `l`,
  `o` and `u`, not used by another note. An id is found only exactly as
  it is written.
- Commands that run at the same time wait for each other.
- The first command of a new witt brings an old database up to date. From
  version 2, which kept tags apart from the content, it writes them as the
  last line of every note and every revision, and leaves the database as
  it was in `witt.db.v2`. If it cannot make that copy, nothing changes.
  An older witt refuses the new database. Restart a `witt serve` that was
  running: it would go on writing tags the old way.
- From version 6, which had one user, the first command also gives the
  database users with passwords, and leaves it as it was in `witt.db.v6`.
  Install the CLI and the app together (`just install`): the first one
  to run upgrades the database, and the other one then refuses it.
- From version 7, which kept the revisions in a table of their own, the
  first command also moves them into the log of events (see Events),
  and leaves the database as it was in `witt.db.v7`. Every revision
  keeps its number, text, reason, source and time, and each note in the
  trash the time it was deleted. The time of a note's last change becomes
  that of its last revision, and its tags and links those of its text. If
  anything else would change, such as a text that is not UTF-8, the
  command fails and the database stays as it was.
- If the error is `note 7k3mx9 (<id>): revision 2: the text is not UTF-8`,
  copy `witt.db` to a safe place and correct that text with `sqlite3`. Take
  the long `<id>` from the error, as another user may have a note `7k3mx9`:

  ```sh
  sqlite3 witt.db "SELECT writefile('text.md', content) FROM revisions
    WHERE note_id = '<id>' AND revision = 2"
  # save text.md as UTF-8, then
  sqlite3 witt.db "UPDATE revisions
    SET content = rtrim(CAST(readfile('text.md') AS TEXT), char(10))
    WHERE note_id = '<id>' AND revision = 2;
    UPDATE notes SET content = (SELECT content FROM revisions
      WHERE note_id = notes.id AND revision = notes.revision)
    WHERE id = '<id>'"
  ```

  The second `UPDATE` is for the note's last revision, whose text is in
  `notes` too. A `the reason is not UTF-8` is in the column `reason`.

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

- `create` and `write` read the content from stdin. Blank lines around
  it are dropped. No content, or a terminal as stdin, is an error.
- Text is UTF-8. A content, edit or reason that is not is refused, also
  inside the JSON of `patch` and of an imported file.
- Frontmatter with an id at the start of the input is dropped, so the
  output of `read` can be passed to `write`. A leading `---` block
  without an id, one that is never closed or one that is not valid YAML
  is content.
- `write` replaces the whole content.
- `patch` takes a JSON array of edits on stdin, and applies them to the
  current local Markdown content (without the frontmatter that `read`
  prints). For example:

  ```json
  [
    {"op":"replace", "old_text":"old text", "new_text":"new text"},
    {"op":"append", "text":"another line"},
    {"op":"prepend", "text":"a new first line"}
  ]
  ```

  `replace` matches non-empty `old_text` exactly once, case-sensitively;
  `new_text` can be empty to delete the match. `append` and `prepend`
  insert non-empty `text` at the end or beginning on a separate line.
  Include extra line breaks in `text` when needed. Edits run in order;
  failure of any edit changes nothing. The error says which edit failed
  (numbered from 1) and why. Blank lines around the final content are
  dropped, and the final content must not be empty. A successful patch
  prints a JSON object with `id`, `revision`, `hash`, `changed` and the
  applied `edits`.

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

- Every create, write and patch records a revision of the note: its whole
  content and tags, the time, and the reason given by `-m`. A command
  that changes nothing records none. A patch records one revision for
  all its edits.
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
- To bring an old revision back, pass it to `write`. That makes a new
  revision.

## Events

- The revisions, and the deletions and restores in the trash, are events
  in one log, and the notes follow from it. An event has its author: the
  person, an agent, `witt` itself for what a sync makes, or unknown.
  Nothing prints it.
- A command finds the agent that runs it in the environment, the first of
  these that is there:
  1. `AI_AGENT`, which Claude Code sets: what is before the first `_`, in
     lowercase, if that is letters, digits and hyphens, at most 64.
  2. `CODEX_THREAD_ID`, which Codex sets: the agent is `codex`.
  3. `ANTIGRAVITY_AGENT`, which Antigravity sets: the agent is
     `antigravity`.

  Otherwise the author is unknown, not the person. It is what the
  environment says, not a proof: an agent that another agent starts can
  come out as the other.
- On the page and in the app the author is the person, and with the API
  token an agent without a name.

## Export and import

`export` saves all the notes with their history to one new file, and
`import` adds them to another witt, such as a fresh installation.

- `export` prints `exported 42 notes`. It does not overwrite a file that
  is there. Only its owner can read the new file.
- The file has the notes that this computer has. If `export` warns that
  the sync before it failed or stopped, some notes of the server can be
  missing: export again, to another file.
- The file is a zip. `witt.json` has every note: its id, and each
  revision's number, content, reason, source, author and time, the author
  as in `api.md`. A revision without an author, as in a file made before
  they were recorded, gets the one that its source tells. `notes/<id>.md`
  is the current text as `read` prints it, for people to read. `import`
  ignores it, so edits to it change nothing.
- `import` keeps the ids, the revisions and their times. It prints
  `imported 40 notes, skipped 2`. A note whose id is taken, also by a
  note in the trash, is skipped: the note that is there stays as it is,
  and stderr names the id. That is not a failure, and the skipped note
  may go unchecked.
- With a remote, a note that is in the server's trash goes back to the
  trash at the sync after `import`. Restore it on the server instead.
- If the file is not such a zip, has another version or holds an invalid
  note, `import` fails and nothing changes.
- Notes of other users, notes in the trash, accounts and tokens are not in
  the file. It is not encrypted.

## Remote

A remote is a hosted witt that the notes are synced with. It is set in
the file `$WITT_HOME/remote`, made by hand: lines `key = value`, with the
keys `url` and `token`. Blank lines and lines starting with `#` are
skipped. A missing `url` or `token`, or another key, is an error.

- Without the file a command makes no network request and prints nothing
  about sync.
- If group or others have any access to the file, a command does not sync. It
  prints a warning on stderr that names the file and its permissions, and
  does the rest of its work.
- `read`, `search`, `history` and `export` sync before they run. `create`,
  `write`, `patch` and `import` sync after they have saved and printed their
  result. `help` and `serve` do not sync.
- A sync is limited to about two seconds. If the server cannot be
  reached, answers with an error or the time runs out, the command still
  does its work and prints its usual output. It prints a warning on
  stderr. Its exit status is that of the command itself, so a failed sync
  alone does not make it non-zero. A write is saved locally whether or not
  the sync works.
- A note keeps its id and all its revisions on both sides. A revision
  made by the CLI keeps the source `cli` on the server, and keeps its
  author.
- A note changed on both sides becomes the server's version. The local
  edits are saved as a new note, with each of them in its history, then
  one by `witt` that tags it `conflict` and names the original id, and
  stderr names both ids. A note with the same id on both sides
  but a different first revision is left as it is on both, and stderr
  names the id.
- Warnings go to stderr only. stdout is the same with and without a
  remote.

## Serve

`witt serve [--addr host:port]` shows the notes in a web page and gives
the page a JSON API under `/api`. It prints `witt is at http://...` with
the address to open, and runs until interrupted with Ctrl-C or SIGTERM.

- The default address is `127.0.0.1:8080`, which only this computer can
  reach. A port of 0 picks a free one, and the printed address has it.
  For an address such as `0.0.0.0` that means any, the printed address
  uses `localhost`.
- The page asks for a sign-in. The first visit from this computer has
  a sign-up, which gives the notes made with the CLI their owner: the
  username and password. From another device, a sign-up makes a new,
  empty account. Once the notes are claimed, a sign-up from this
  computer makes a new account too. For an address that is not loopback,
  `serve` warns on stderr that anyone on the network can sign up, and
  that the connection is not encrypted.
- A username has 1 to 39 letters, digits or hyphens, does not start or
  end with a hyphen or have two in a row, and is kept in lowercase. A
  password has at least 15 characters.
- `WITT_PUBLIC_HOST`, a domain name, alone makes the server hosted: see
  `docs/api.md`.
- `WITT_LOGIN_USER` and `WITT_LOGIN_PASSWORD` give the installation's
  user the first username and password, as a sign-up would, for a
  server that is upgraded or new. `WITT_LOGIN_USER` must fit the username
  rules (a-z, 0-9, single hyphens, not a reserved name; uppercase becomes
  lowercase), or `serve` refuses to start. They go together. Once the user has a
  password they are not read, and `serve` warns about that on stderr.
- `WITT_API_TOKEN`, at least 32 printable characters without spaces,
  lets a program use the API as the installation's user, with
  `Authorization: Bearer`. Without the variable no token works. It is
  the token of `remote`.
- A request is refused unless its `Host` is `localhost` or an IP address.
  This keeps a page of another site from using the server through a name
  that it controls. Writes from another origin are refused too.
- Revisions made through the page have the source `web`.
- `docs/api.md` describes the API, and the settings for hosting with a
  sign-in and an API token.
