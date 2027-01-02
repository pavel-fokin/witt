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

`read`, `history`, `write` and `patch` also take the address of a link to
the note, `witt://notes/<id>`, in place of the id. The output is the same.
A whole markdown link, or the address of a page, is not taken.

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
- From version 8, the first command also gives the events a place for
  the order of the hosted server, and tokens what they are for, and
  leaves the database as it was in `witt.db.v8`. A database that has
  notes by then does not sync, see "A database from before the exchange
  of events" under Remote.
- From version 9, the first command also leaves the database as it was in
  `witt.db.v9`.
- From version 10, the first command also gives the API tokens names, and
  leaves the database as it was in `witt.db.v10`.
- From version 11, where notes could be archived, the first command also
  brings those that were back among the others, and leaves the database as
  it was in `witt.db.v11`.
- From version 12, the first command also gives the database a place for who
  has which note, and leaves it as it was in `witt.db.v12`.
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

- A shared note has more lines after the id: `shared_by: anna`, the person
  whose note it is, if that is another one, and `shared_with: [ben, carl]`, the
  other people who have it. `write` drops them with the rest.
- The title is the first non-blank line of the content as the page shows it,
  without its leading `#`s and other markup, such as `**`. If nothing of it
  shows as text, as with an image alone, the line is given as written.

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
  (numbered from 1) and why. If the edits have the wrong form, it also
  shows an example, the same as `witt help`. Blank lines around the
  final content are dropped, and the final content must not be empty. A
  successful patch prints a JSON object with `id`, `revision`, `hash`,
  `changed` and the applied `edits`.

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
  joined by commas. Without a query the most recently updated come first.
- A note answers the query if it has all of its words, in any order and
  anywhere in the text that the page shows, code included. The query is not
  a pattern. What does not matter: case, in any alphabet or locale; marks on
  letters, so `Godel` finds `Gödel` and `ещё` finds `еще`, but `й` and `и`
  are two letters; the kind of quotes and dashes; markdown in the query.
- A word is also found in its other forms, in Russian and English, and as a
  part of a longer word.
- The best come first: the notes with all the words in the title, then with
  the query as a phrase, then with all the words as typed, then the others.
  Those alike keep the order by the last update.
- The id of a note finds the note, first, and then those that link to it or
  mention it. So does a link to it, `witt://notes/<id>`, also as `Copy link`
  on the page gives it, and the address of its page.
- The address of a site or a page finds the notes that link there. Other
  words are not looked for in addresses.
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
  also records its `source`: `cli`, `web`, `api` (a program with an
  API token, see `api.md`), or unknown for revisions made before it was
  recorded. `history` does not print it.
- `history` prints one line per revision: its number, the time in UTC
  such as `2026-12-16T10:15:30Z`, and the reason, separated by tabs. The
  newest comes first. The reason is empty if there was none. A revision of
  another person in a shared note has one more column, which names them, as `anna`,
  and before them their agent, as `claude-code · anna`.
- `read --rev n` prints the note as it was in revision `n`. A number that
  the note does not have is an error.
- To bring an old revision back, pass it to `write`. That makes a new
  revision.

## Events

- The revisions, the deletions and restores in the trash, and the saved
  views of the page are events in one log, and the notes and the views
  follow from it. An event has its author: the person, an agent, `witt`
  itself for what a sync makes, or unknown. `history` prints only that of
  another person.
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

## Reads

`witt read`, also of an old revision, records after it has printed the
note who read which revision of it, with the author above and the source
`cli`. No other command does. If that cannot be recorded within half a
second, such as while another program writes to the database, the read is
left out: the output and the exit status stay the same, and nothing is
said.

The page of a note shows how often it was read and by whom: by the person,
on any page or in the app, and by each agent. A read is exchanged with a
remote like other events: `read` syncs before it reads, so its own read
goes with the next sync.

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
  they were recorded, gets the one that its source tells. One of another person in a
  shared note names them in `person`, and has an unknown author once it is imported. `notes/<id>.md`
  is the current text as `read` prints it, for people to read. `import`
  ignores it, so edits to it change nothing.
- A file from a witt that could archive notes is imported without that.
- `import` keeps the ids, the revisions and their times. It prints
  `imported 40 notes, skipped 2`. A note whose id is taken, also by a
  note in the trash, is skipped: the note that is there stays as it is,
  and stderr names the id. That is not a failure, and the skipped note
  may go unchecked.
- With a remote, an imported note is a new one. If the server has another
  note with its id, the sync gives the imported one another id.
- If the file is not such a zip, has another version or holds an invalid
  note, `import` fails and nothing changes.
- Notes of other users, also those that they share, notes in the trash, views, accounts and tokens are
  not in the file. It is not encrypted.

## Remote

A remote is a hosted witt that the notes are synced with. It is set in
the file `$WITT_HOME/remote`, made by hand: lines `key = value`, with the
keys `url` and `token`. The page of the server gives both: open `Settings`, press
`New computer`, and copy them from there. `token` can also be the server's
`WITT_SYNC_TOKEN` (see `api.md`). Blank lines and lines starting with `#` are skipped. A
missing `url` or `token`, or another key, is an error.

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
  the sync works. What a sync has done stays done, and the next one goes
  on.
- A sync exchanges events (see Events): each side gets the ones it lacks.
  A note keeps its id and all its revisions on both sides, with their
  content, reason, source, author and time, and is in the trash on both
  or on neither.
- If the text of a note was changed on both sides, the local edits are made
  again on that of the server: the note gets the lines that they changed, and keeps
  the others as the server has them. Of a line that both changed, the local one
  stays. The history has every text. If a note was deleted or restored on both
  sides, what the server has wins.
- The notes that other people share with the account come here too, with their
  whole history and the usernames of all who have them, and what is changed here
  goes back. Who has a note is changed on the page of the server.
- A note that is no longer shared with the account goes from this computer. If
  it has changes that the server never got, its text is saved as a new note, and
  stderr names both ids.
- If a view was changed on both sides, the change that reaches the server
  last wins, also over a deletion.
- If a new local note has the id of another note on the server, the local
  one gets another id, and stderr names both. Links to the old id then
  lead to the server's note.
- The first sync gives the database the account of the token: the notes
  made here go there, and the account's notes come here. From then on the
  database syncs with that account only. If the remote leads to another
  one, nothing is exchanged, and stderr says so.
- If the server was put back from an older copy, a sync gives it again
  what it has lost and this computer has.
  The server then ends the sharing of your notes, as the copy can have people who
  no longer have them: share them again. Stderr says so. Your last changes of a note that another person
  shares are saved as a new note if the server may have lost them.
- If the server has a kind of event that this witt does not know, the
  sync stops there, and stderr says to update witt. The commands go on
  with the local notes. So update the server first, then this computer:
  a server that does not know a kind of event leaves it out, stderr says
  so, and it takes the event once it is updated.
- Warnings go to stderr only. stdout is the same with and without a
  remote.

### A database from before the exchange of events

An older witt synced revisions, and the server has the same history under
other ids than this computer. So a database that had notes before witt
exchanged events does not sync: every sync says so and sends nothing. The
commands go on working with its notes. To sync again, move its notes to a
new database. Close the app, stop `witt serve` and the agents first. If
there is a `witt.db.before-events` already, `mv -n` leaves both files as
they are: choose another name, as that one may have notes that are nowhere
else.

If it was synced with the server, the server has its notes:

1. Set it aside: `mv -n ~/.witt/witt.db ~/.witt/witt.db.before-events`.
2. Put a token of the server in `~/.witt/remote`, as above.
3. Run `witt search` until it prints no warning. That fills a new database
   from the server.

What never reached the server is only in the old file. Keep the file.

If it was never synced:

1. `witt export notes.zip`
2. `mv -n ~/.witt/witt.db ~/.witt/witt.db.before-events`
3. `witt import notes.zip`

Notes in the trash are not exported: they stay in the old file. An account
for `witt serve` is in the old database too, so create it again from this
computer.

## Serve

`witt serve [--addr host:port]` shows the notes in a web page and gives
the page a JSON API under `/api`. It prints `witt is at http://...` with
the address to open, and runs until interrupted with Ctrl-C or SIGTERM.

- The default address is `127.0.0.1:8080`, which only this computer can
  reach. A port of 0 picks a free one, and the printed address has it.
  For an address such as `0.0.0.0` that means any, the printed address
  uses `localhost`.
- The page asks for a sign-in. The first account created from this computer
  gives the notes made with the CLI their owner: the username and password.
  One created from another device is new and empty. Once the notes are
  claimed, one created from this computer is new too. For an address that
  is not loopback, `serve` warns on stderr that anyone on the network can
  create an account, and that the connection is not encrypted.
- A username has 1 to 39 letters, digits or hyphens, does not start or
  end with a hyphen or have two in a row, and is kept in lowercase. A
  password has at least 15 characters.
- `WITT_PUBLIC_HOST`, a domain name, alone makes the server hosted: see
  `docs/api.md`.
- `WITT_LOGIN_USER` and `WITT_LOGIN_PASSWORD` give the installation's user
  the first username and password, for a server that is upgraded or new.
  `WITT_LOGIN_USER` must fit the username rules (a-z, 0-9, single hyphens,
  not a reserved name; uppercase becomes lowercase), or `serve` refuses to
  start. They go together. Once the user has a password they are not read,
  and `serve` warns about that on stderr.
- `WITT_API_TOKEN`, at least 32 printable characters without spaces,
  lets a program use the API and the MCP server as the installation's
  user, with `Authorization: Bearer`. Without the variable no such token works.
- `WITT_SYNC_TOKEN`, by the same rules and with another value, is for
  `/api/events` of a hosted server, see `api.md`. It opens nothing else.
  It is a token for `remote`, of the installation's user.
- `WITT_RESTORED`, any text such as the date, ends the sharing of all notes
  once for each text, before anything is served. Set it when you put the database
  back from a copy: in the copy notes can be shared with people who no longer have
  them, and the computers give back what was written since.
- A request is refused unless its `Host` is `localhost` or an IP address.
  This keeps a page of another site from using the server through a name
  that it controls. Writes from another origin are refused too.
- Revisions made through the page have the source `web`.
- `docs/api.md` describes the API, and the settings for hosting with a
  sign-in and an API token.
