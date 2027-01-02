# witt

Shared notes for a person and their AI agents.

Keep your personal and work notes in one place, read and edit them
yourself, and let your agents find, read and change them too. Notes are
markdown, with a history of every change, and some are skills an agent
can follow. witt grows only where use shows a need.

## Install

witt has two parts: the `witt` CLI, which keeps the notes, and a
plugin that teaches your agent to use it.

Install the CLI. There are no releases yet, so build it from the source.
That needs Go, Node and [just](https://just.systems), and on a Mac the
Xcode command line tools:

```sh
git clone https://github.com/pavel-fokin/witt
cd witt
just install
```

It puts `witt` in `~/.local/bin`, and on a Mac also the app into
`~/Applications`. If `witt` is not found after that, add this line to
your shell profile: `export PATH="$HOME/.local/bin:$PATH"`.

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

Then ask your agent to save a note to witt.

## Update

To update the CLI, run `git pull` and `just install` in the cloned folder.
To update the plugin:

```sh
claude plugin marketplace update witt && claude plugin update witt@witt
codex plugin marketplace upgrade witt && codex plugin add witt@witt
agy plugin install https://github.com/pavel-fokin/witt/tree/main/plugins/witt
```

Restart the agent to load the new version.

## Use

```sh
echo "a note #idea" | witt create                      # prints the id
witt read <id>                                         # --rev 1 for an old revision
witt history <id>                                      # revisions, when and why
echo "a revised note #idea #witt" | witt write <id> -m "why it changed"
echo '[{"op":"replace","old_text":"revised","new_text":"clarified"}]' | witt patch <id>
witt search [--tags idea,witt] [query]
witt export notes.zip                                  # all notes and their history, to one file
witt import notes.zip                                  # add them to another witt
witt serve                                             # the notes in a browser, at http://127.0.0.1:8080, with sign-in
```

`witt serve` asks for a sign-in. On the first visit from this computer,
create an account: it gets the notes you made with the CLI. An account
created from another device is new and empty. A username is like GitHub's:
letters, digits and single hyphens, at most 39. There is no way to change or
reset a password. Set `WITT_PUBLIC_HOST` to the domain to host it. Anyone
who opens a hosted witt can create an account there, which never gets the
notes that exist: `WITT_LOGIN_USER` and `WITT_LOGIN_PASSWORD` give the
account with those its credentials, and are ignored with a warning once it
has a password. `WITT_LOGIN_USER` must fit the username rules (a-z, 0-9,
single hyphens, not a reserved name; uppercase becomes lowercase), or
`serve` refuses to start. `WITT_SYNC_TOKEN` is for sync: it opens only the
exchange of events, `/api/events`, for the first account. See `docs/cli.md` and `docs/api.md`.

To give a program, such as an agent's adapter, your notes, open `Settings`
in the menu with your username and make a token for it. Its name is in the
history of what it changes. The token is shown once; revoke it there when
the program should have no access. `WITT_API_TOKEN` is one more token, of
the first account, which the server sets.

An agent can also use the notes without the CLI, through the MCP server of
`witt serve` at `/mcp`. Make a token for it as above, and add the server. In
Claude Code:

```sh
claude mcp add --transport http witt https://witt.example.com/mcp \
  --header "Authorization: Bearer <token>"
```

In Codex, with the token in the environment variable `WITT_TOKEN`:

```sh
codex mcp add witt --url https://witt.example.com/mcp --bearer-token-env-var WITT_TOKEN
```

In Claude on the web, add a custom connector with the same address and the
token as an API key, sent as `Authorization: Bearer`.

ChatGPT needs no token, but a hosted witt. Add a custom MCP server there
with the same address and OAuth as the authentication. It opens a page of
witt, where you sign in or create an account, and press Allow. It then has
access for 90 days, or until you revoke it in `Settings`. Other apps cannot
connect this way. To see the instructions again, open `Connect ChatGPT`
in `Settings` under `Access`. See `docs/api.md`.

Only you delete notes, from the page of a note in `witt serve` or the app.
A deleted note stays in Recently deleted for 30 days, where you can restore it.
There is no command for it, and an API token cannot.

On a hosted witt, `Share` in the menu of a note gives it to other people, such as a
shopping list to somebody at home. Invite a person by their username, or make a link
for one who has no account yet. You then read and change the same note, also at
the same time: both edits stay, and of a line that two people changed the last
one saved does. The people you invite see its whole history, and their agents can
change it as yours can. The history and the reads name each person. Only you can delete the
note, stop sharing it or remove somebody, and they can leave it and keep a copy.
`Shared` in the panel lists these notes.

Under a note, the page says how often it was read, by you and by each
agent, and when each last did: `witt read` and reading with an API token
count, and so does a note that you have had open for 5 seconds.

Tags organize notes. Write one anywhere in a note as `#idea`, and `search
--tags` lists the notes that have all the given tags. A note tagged
`skill` holds a procedure, such as how to build a decision tree, that an
agent follows when asked. One tagged `archived` may be out of date: agents
rely on the other notes first. It stays in the lists and is found as any note.

On the page, choose tags and press `Save view` to give the choice a name.
The panel lists all views in the order you saved them. Each view shows the
notes that have all its tags. Choose those same tags in any order to open
the view. New notes you start from the list already have its tags.
Views are on every device that syncs.

Open `Tags` in the panel to see all tags or find notes without tags. Type
`#` in the editor to see the most used tags. The search also finds a tag
by the start of its name.

Notes live in a SQLite database, `~/.witt/witt.db`, with every revision
of them. To back them up, copy that file, or run `witt export notes.zip`
and restore with `witt import notes.zip`. The exported file has the notes
of one account, the one the CLI uses: to back up a server with several,
copy its database. It has no trash, views, accounts or tokens, and is not
encrypted. `import` reads its `witt.json`: edits to the `.md` files in it
are ignored. Set `WITT_HOME` to use another folder.

## Mac app

witt.app shows the same notes in a window of its own, without a running
`witt serve`. `just install` builds it together with the CLI. Update both
at once, since they share the database: the first command of a new version
brings it up to date and leaves the old one next to it, such as
`witt.db.v12`, and an older witt refuses it. The app needs no sign-in. It
opens `~/.witt`: a `WITT_HOME` set in the shell does not reach an app
started from the Dock.

Closing the window saves the edit and leaves the app in the Dock. Cmd+Q
quits it.

## Sync with a hosted witt

witt can keep the notes of this computer and a hosted witt the same, in
both directions, and those that others share with you too. It is off until you make the file `~/.witt/remote`,
by hand. Open `Settings` in the hosted witt, press `New computer`, and copy
what it shows into the file:

```
url = https://your-witt.example.com
token = <the token>
```

Run `chmod 600 ~/.witt/remote`. If group or others have any access to the file,
witt does not sync and says so on stderr. Without the file witt never
touches the network.

- `read`, `search`, `history` and `export` sync before they run. `create`,
  `write`, `patch` and `import` sync after they have saved and printed.
- The Mac app syncs when it starts, after every save and once a minute.
  It says `Not synced` in the panel, or above the list of notes while the
  panel is hidden, after a sync that failed; run `witt search` to see why.
- A sync of a command has a short deadline, about two seconds. If the
  server cannot be reached, the command still works on the local notes,
  exits as it would have and prints a warning on stderr.
- A note keeps its id and every revision on both sides. Deleting and
  restoring a note reaches the other side too.
- When witt gets something new to sync, update the server first, then every
  computer.
- If a note's text was changed on both sides, both edits stay in the note. Of a
  line that both changed, the one that is synced last stays, and the history has
  the other.
- If two different notes have the same id, the local one gets another,
  and witt says so on stderr.

Back up `~/.witt/witt.db` and the server's database before the first
sync. The first sync adds the notes each side lacks to the other, and
ties the database to that account.

If this computer synced with an older witt, its database does not sync
with this one. See [how to move to a new one](docs/cli.md#a-database-from-before-the-exchange-of-events).

A backup of the whole `~/.witt` folder includes the token.

## Develop

`just install` builds this checkout, with what [Install](#install) lists.
`just dev` runs the server and the web page with reload, on notes of its
own in `.dev`; it also needs `watchexec`. Create an account at the page's
address on this computer to see the `.dev` notes. `just test` runs the tests.
