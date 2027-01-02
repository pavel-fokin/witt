# witt HTTP API

The JSON API that `witt serve` gives under `/api`. The web page uses it,
and so can a program, such as an agent's adapter. `internal/server`
tests check it.

## Access

Every person has an account: a username and a password. The local
server, `witt serve`, and the hosted one both require signing in. Only
the desktop app does not: it shows the notes of the user of the
installation in its own window, with no port.

Each request sees and changes only the notes of its user, and those that
others share with them, see Sharing. Any other note of another user is
answered as one that does not exist (404), and two users may have notes
with the same id.

### Accounts

- `GET /signup` and `POST /signup` are the page and the form that make an
  account from `username` and `password`, and sign the person in. A
  username has 1 to 39 lowercase letters, digits or hyphens, with no
  hyphen at either end or two in a row, and a few names are not given:
  paths of the server, such as `api` and `login`, and those that seem to
  speak for witt, such as `support`. Uppercase letters are made lowercase.
  A password has at least 15 characters. Anyone who reaches the server can
  create an account.
- `GET /login` and `POST /login` are the sign-in page and form. A wrong
  username or password gets the same answer, 401, which does not say
  which.
- `POST /logout` ends the session and sends the person to `/login`. The
  session's cookie does not work again.
- A person who is signed in and opens `/login` or `/signup` is sent to
  `/`. If the page where an app asks for access sent them there, they go
  back to it, see Connecting an app.
- A page without a session is sent to `/login`, but `/` of the hosted
  server is then a page that says what witt is. The API and any request
  that is not a `GET` get 401.
- After 10 failed sign-ins within a minute for one username, wherever they
  come from, sign-ins for that username are refused with 429 and
  `Retry-After: 60`. So someone who knows a username can keep its person
  from signing in for as long as they go on. Sessions and tokens that exist
  still work.
- Only four passwords are checked at the same time. Up to 100 other sign-ins
  and new accounts wait, and any more get 503.
- A session lasts 30 days from the sign-in. The cookie is `HttpOnly` and
  `SameSite=Lax`.

The first time witt runs on a computer, it makes a user without a
password for the CLI and the desktop app. On the local server, an account
created from the same computer (a loopback address) is that user with the
chosen username and password, if it has none yet, so that the notes made
with the CLI are the account's. One created from another address is new. The
hosted server never does this: all accounts created there are new.

### The local server

Its default address is loopback, which only this computer can reach. A
request is refused with 403 unless its `Host` is `localhost` or an IP
address. The session cookie is `witt_session`, without `Secure`, so that
signing in works over http.

### The hosted server

`WITT_PUBLIC_HOST` alone makes `witt serve` hosted. These environment
variables are for it:

| Variable              | What it is                                              |
| --------------------- | ------------------------------------------------------- |
| `WITT_PUBLIC_HOST`    | The domain name it serves, such as `witt.example.com`   |
| `WITT_LOGIN_USER`     | Optional: the username for the installation's user      |
| `WITT_LOGIN_PASSWORD` | Optional: its password, at least 15 characters          |
| `WITT_API_TOKEN`      | Optional: a token for programs, at least 32 printable ASCII characters without spaces |
| `WITT_SYNC_TOKEN`     | Optional: the token for the exchange of events, by the same rules |
| `WITT_RESTORED`       | After the database was put back from a copy: any text, such as the date |

`WITT_LOGIN_USER` and `WITT_LOGIN_PASSWORD` go together. They only give the
user of the installation, the one the CLI uses, a username and a password
while it has none: the notes that exist stay with it. When it has a password
already, the variables are not read, and `witt serve` prints a warning. They
are how an existing hosted witt keeps its sign-in, and how a new one gets
its first account. Set them before others can reach a new server: once
somebody has taken the username on the page, `witt serve` refuses to start
with it. Anyone else creates an account on the page.

A hosted server answers only requests whose `Host` is
`WITT_PUBLIC_HOST`, and refuses any other with 403. The session cookie is
`__Host-witt_session`, with `Secure`. Answers have `Cache-Control:
no-store`, but those of `/mcp` `no-cache`.

### API tokens

A program sends a token in every request instead of a session:

```
Authorization: Bearer <token>
```

A request with it acts as the user of the token and sees what that user
does. It does not open `/api/events`. There are two kinds, besides the
tokens of connected apps, which open only the MCP server, see Connecting an
app:

- Those that a person makes on the page, in Settings, one for each
  program. Each has a name, the author of what is done with it, and works
  until the person revokes it. See Tokens.
- `WITT_API_TOKEN`, which belongs to the user of the installation and has
  no name. Each start of the server sets it, or removes it when the
  variable is not set, and leaves the others as they are. Make it random,
  such as with `openssl rand -hex 32`: wrong tokens are not counted, so
  only its length keeps it from being guessed.

- A request with an `Authorization` header is judged by that header
  alone, even if it has a session cookie too. If the header is not
  `Bearer` with a token that works, the answer is 401 with
  `WWW-Authenticate: Bearer realm="witt"`. For `/mcp` of a hosted server the
  header says more, see Connecting an app.
- A request with neither the header nor a session gets 401.
- A token works only under `/api` and for the MCP server, see MCP, not for
  the page.
- It cannot delete or restore a note, see Trash, or say who has one, see
  Sharing, has no views, see Views, and cannot manage tokens, see Tokens. A note or a revision that it gets
  is recorded as read, see Reads.
- Revisions made with a token have the source `api` and as the author an
  agent with the name of the token, if it has one. Those made through the
  page have `web` and the person.
- A write request whose `Origin` or `Sec-Fetch-Site` header says it
  comes from another site gets 403. A program should send neither.

### The sync tokens

A sync token is for the exchange of events, sent in the same header. It
opens `/api/events` and nothing else. On a hosted server a person makes one
for each of their computers on the page, in Settings, see Tokens.

`WITT_SYNC_TOKEN` is one more, without a name, which belongs to the user of
the installation. It follows the rules of
`WITT_API_TOKEN`: each start sets it, or removes it when the variable is
not set. `witt serve` does not start if the two have the same value. Only
the hosted server has `/api/events`.

The hosted server gives events their order at its start and with each of
its own writes. What a `witt` command writes on the server's computer
meanwhile, such as `witt import`, reaches the other computers after one of
these: restart the server.

## Conventions

- Bodies are JSON. A request with a body must have
  `Content-Type: application/json`, or it gets 415. A body that is not
  valid UTF-8 gets 400, and nothing changes.
- An error is answered with its status and `{"error": "<message>"}`. The
  message is for a person.

| Status | When                                                        |
| ------ | ----------------------------------------------------------- |
| 400    | The input is invalid: no content, a bad tag, bad JSON       |
| 401    | No credentials, or wrong ones                               |
| 403    | A host or an origin that is not allowed, or what only the owner of a shared note can do |
| 404    | No such note, revision or view, or no such path             |
| 405    | A method that the path does not have                        |
| 409    | The note was changed after the revision the edit started from, another view has the name, or an invitation cannot be made or accepted |
| 415    | A body that is not `application/json`                       |
| 500    | Something failed on the server                              |
| 429    | Too many failed sign-ins (the page only)                    |
| 503    | The session could not be checked, or too many sign-ins and new accounts wait |

- A note id is the 6-character id, such as `7k3mx9`, exactly as written.
- Times are UTC in the form `2026-12-16T10:15:30.000Z`.
- Tags are lowercase, without `#`. They are written in the content as
  `#tag`, and the server finds them there: no request sends them apart.
- A note's title is the first non-blank line of its content as the page shows
  it, without its leading `#`s and other markup, such as `**`. If nothing of it
  shows as text, as with an image alone, the line is given as written.

## Objects

`NoteSummary`:

```json
{
  "id": "7k3mx9",
  "title": "Title",
  "tags": ["idea", "witt"],
  "revision": 3,
  "hash": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
  "updatedAt": "2026-12-16T10:15:30.000Z"
}
```

`revision` is the number of the latest revision. `hash` is the SHA-256 of
the content, in lowercase hex.

In a list, a person's note can also have `"unread": true`, see Reads. The API
token does not get it.

A shared note also has `"sharedBy": "anna"`, the username of the person whose
note it is, if that is another one, and `"sharedWith": ["ben"]`, the other
people who have it, see Sharing. The answers that make or restore a note leave them out.

A summary found by a query can have two more fields. `"excerpt"` is the
piece of the text, under the title and without its markup, that answers the
query best. `"matched"` lists the words found, as the note has them, up to
30, those of the excerpt first.

A summary in the trash has one more field, `"deletedAt":
"2026-12-16T10:15:30.000Z"`: when the note was deleted.

`Note` is a `NoteSummary` with `"content": "<markdown>"`.

`RevisionSummary`:

```json
{
  "number": 2,
  "reason": "why it changed",
  "source": "api",
  "actor": {"type": "agent", "id": "claude"},
  "createdAt": "2026-12-16T10:15:30.000Z",
  "length": 120
}
```

`reason` is `""` if none was given. `source` is `cli`, `web`, `api`, or
`""` for revisions made before it was recorded. `actor` is as in Events, but
the `id` of a person is their username, `another person` if witt does not
know them, and the person who asks has none. An agent of another person, in a
shared note, comes with `"person": "anna"` beside `actor`. `length` is that of the content, in characters.

`Revision` is a `RevisionSummary` with the note as it was in it:
`title`, `tags` and `content`.

## Endpoints

### `GET /api/notes?q=<text>&tags=<a,b>`

Searches the notes and returns an array of `NoteSummary`. Both parameters
are optional; without them, all notes are returned.

- `q` keeps the notes that answer it, the best first, by the rules under
  Search in `cli.md`. Without it the most recently updated come first.
- `tags` is a comma-separated list, without `#`, and keeps the notes that
  have all of them. A value that cannot be a tag is a 400.

A deleted note is left out of every list and search. Reading it, its
history or a revision, writing or patching it, answer 404 as for an unknown id.

### `POST /api/notes`

Makes a note. The body is `{"content": "<markdown>", "reason": "<why>"}`;
`reason` is optional. Leave `tags` out of the body, even empty: tags are
written in the content as `#tag`, and a body with them gets 400. Answers
201 with the `Note`.

### `GET /api/notes/{id}`

Returns the `Note`. With an API token that is recorded as a read, see
Reads.

### `PUT /api/notes/{id}`

Replaces the whole content. The body is
`{"content": "<markdown>", "reason": "<why>", "revision": <n>, "hash":
"<hash>"}`, where `revision` and `hash` are those of the note the edit
started from, as `GET` gave them. `revision` is required. `hash` is
optional, but send it to a local witt that syncs: a sync can put another
text under the same revision number. A body with
`tags` gets 400, as for `POST`. If the note has another revision or text
by now, nothing changes and the answer is 409: read it again and redo the
edit. Answers 200 with the `Note` as it is after the write. Content that
does not differ makes no revision. If the content is already what is
sent, the answer is 200 whatever the revision and hash, so a repeated
request is safe.

The page can send `"base": "<markdown>"`, the content that the edit started
from, in place of `revision` and `hash`. The note then gets the lines that the
edit changed, and keeps those that were changed in it since. Two additions at
one place are both kept, but once if one has all lines of the other. If both
changed the same line, the answer is 409, or with `"overwrite": true` the line of
the edit stays. The page sends that for what the person writes, and not for the
to-dos they tick, so that none comes back that was deleted meanwhile. With an
API token `base` and `overwrite` have no effect: a program reads the note again, and
sees what its edit means there.

The page also sends `"id": "<uuid>"`, a new one for each edit. If it did not get the
answer, it sends the same again: the edit is made once, and the answer is the note
as it is by then. And every request of the page carries the header `Witt-Account`, with
the id of the user whose page it is. If the session is of another user by then, as
somebody else has signed in in the same browser, the answer is 401 with the id of that
user in the same header.

### `PATCH /api/notes/{id}`

Edits parts of the Markdown content. The body is

```json
{
  "revision": 1,
  "reason": "correct a detail",
  "edits": [
    {"op": "replace", "old_text": "old text", "new_text": "new text"},
    {"op": "append", "text": "a new line"},
    {"op": "prepend", "text": "a new first line"}
  ]
}
```

`revision` is required; `reason` and `hash` are optional, as for PUT.
A changed revision or hash always answers 409, even for an edit that
would change nothing. Leave `tags` out of the body.

The edits follow the same rules as `witt patch` (see `cli.md`): they run
in order, in one transaction. Each replace requires exactly one match.
An invalid edit answers 400 with its number (starting at 1) and the
reason, and an example of `edits` if they have the wrong form; a patch
that would leave an empty note also answers 400.
Nothing is saved if any edit fails.

Answers 200 with the id, revision, content hash, whether the note
changed, and the applied edits:

```json
{
  "id": "7k3mx9",
  "revision": 2,
  "hash": "<content hash>",
  "changed": true,
  "edits": [{"op": "replace", "old_text": "old text", "new_text": "new text"}]
}
```

If the resulting text is identical, the revision and hash stay the
same, and `changed` is false.

### `GET /api/notes/{id}/revisions`

Returns an array of `RevisionSummary`, the newest first.

### `GET /api/notes/{id}/revisions/{number}`

Returns the `Revision` with that number. To bring it back, `PUT` its
content. With an API token that is recorded as a read, see Reads.

### `GET /api/user`

Returns `{"id": "0198f0c2-7d1e-7c3a-9a55-0f6f3c1b2a90", "username": "local",
"signOut": false, "sharing": false}`, the owner of the notes. The `id` stays
when the username changes.
`signOut` is true for a signed-in session, which `POST /logout` ends,
and false with an API token and in the desktop app, which has no sign-in.
`sharing` is true for a session on a hosted server, which alone has the
endpoints that change who has a note.

## Trash

Only the person deletes and restores: these endpoints are for a signed-in
session, on a local or a hosted server, and for the desktop app. With the
API token they do not exist: `DELETE /api/notes/{id}` is a 405, the
others a 404.

A deleted note keeps its id, text and revisions. Nothing is erased when
the 30 days of the trash pass.

### `DELETE /api/notes/{id}`

Puts the note in the trash. Answers 204 with no body, or 404 if there is
no such note, or it is deleted already.

### `GET /api/trash`

Returns the notes deleted in the last 30 days as an array of
`NoteSummary` with `deletedAt`, the most recently deleted first.

### `POST /api/trash/{id}/restore`

Takes the note out of the trash, whether or not it is still listed there.
Answers 200 with the `Note`, or 404 if there is no deleted note with the
id.

## Sharing

The owner of a note can share it with other people who have an account on the
same hosted server. All of them read and change the one note, with its whole
history, and so do their agents and tokens. Only the owner deletes it, restores it,
and says who has it. It is in the lists, the searches and the exchange of events of
each of them.

These endpoints are for a session on a hosted server: elsewhere they are a
404, but `GET /api/notes/{id}/sharing` and `GET /api/invitations`, which the local
server and the desktop app have too. Who has the note but is not its owner gets 403 where only the owner can.

A note that is no longer shared with a person, or that its owner has deleted, is a
404 for them, which says that it is no longer shared. One taken out of the trash is
shared with nobody.

### `GET /api/notes/{id}/sharing`

Returns who has the note, besides the one who asks:

```json
{
  "owner": "anna",
  "members": [{"id": "0198f0c2-7d1e-7c3a-9a55-0f6f3c1b2a90", "username": "ben"}],
  "invitations": [{"id": "0198f0c2-7d1e-7c3a-9a55-0f6f3c1b2a91", "username": "carl"}]
}
```

`owner` is left out for the owner, who alone gets `invitations`, those that
nobody has answered yet. One by a link has no `username`, but `expiresAt`.

### `POST /api/notes/{id}/invitations`

Invites a person: `{"username": "ben"}`. They see the invitation on their page.
With `{}` it makes a link for somebody whose username is not known, or who has
no account yet. Answers 201 with the invitation as in the list and, for a link, its
path in `link`, `/invite/<token>`. No other answer has it. A link works for 7 days and
for one person. A username without an account, or of the owner, is a 400, and
one who has the note already a 409. Somebody invited twice has one invitation.

### `DELETE /api/notes/{id}/invitations/{invitation}`

Takes an invitation back. Answers 204, or 404 if there is none with the id.

### `DELETE /api/notes/{id}/members/{member}`

Takes the note from one person. Answers 204, or 404 if they do not have it.

### `DELETE /api/notes/{id}/members`

Takes the note from all the others, and its invitations back. Answers 204.

### `POST /api/notes/{id}/leave`

Gives up a note of another person. With `{"copy": true}` the answer is 201 with a
new `Note` of one's own, which has the text and not the history. With `{}` it
is 204. For one's own note it is a 400.

### `GET /api/invitations`

Returns the invitations by username of the person who asks, the newest first:
`[{"id": "<uuid>", "from": "anna", "title": "Shopping"}]`. Elsewhere than on a hosted
server there are none.

### `POST /api/invitations/{id}/accept`

Answers 200 with the `Note`, which the person has from now on. If they have another
note with its id, also in the trash, it is a 409 and the invitation stays.

### `DELETE /api/invitations/{id}`

Declines it. Answers 204.

### `GET /invite/{token}` and `POST /invite/{token}`

The page of a link, which is not JSON. It says who shares a note, and what sharing
means, but not its title. Opening it uses nothing up. Accept sends the `POST`, which gives the
note to the person who is signed in and sends them to it. Without a session the page
leads to the sign-in and to a new account, and back.

## Reads

A read says who had which text of a note, and through what. It changes
nothing of the note. It is recorded when an API token gets a note or a
revision, when `witt read` prints one (see `cli.md`), and when the page
says that the person has read one. A read that cannot be recorded within
half a second is left out, and the note is given all the same.

Like the trash, these endpoints are for a session and the desktop app.
With an API token they are a 404.

### `POST /api/notes/{id}/reads`

Says that the person has read a revision: `{"revision": 5}`. The page
sends it once for each time a note or an old revision is opened, when it
has been on the screen for 5 seconds, and again for each text that
somebody else gives the note meanwhile, once that has been there as long. If the server
cannot take it, the page tries again while the note is open. The author is the person, and the
source `web`. Answers 204 with no body, or 404 for no such note or
revision.

### `GET /api/notes/{id}/reads`

Returns how often each author has read the note: the person who asks first,
then other people, then the agents, each time the one who read most first.
`[]` if nobody has.

```json
[
  {"actor": {"type": "user"}, "count": 12, "lastAt": "2026-12-16T10:15:30.000Z"},
  {"actor": {"type": "agent", "id": "claude-code"}, "count": 30, "lastAt": "2026-12-16T11:00:00.000Z"}
]
```

`actor` is as in `RevisionSummary`, with `person` beside it for an agent of
another person.

### Unread notes

In `GET /api/notes` a note is `"unread": true` if its latest text came
through the CLI or the API, a new note included, or from another person, and
the person has not read that text on any device. A text from before the first read of the person that
witt has is not marked: nobody knows whether it was read.

## Views

A view is a choice of tags with a name. The page shows in it the notes
that have all of them. Like the trash, these endpoints are for a session
and the desktop app. With an API token they are a 404.

```json
{"id": "0198f0c2-7d1e-7c3a-9a55-0f6f3c1b2a90", "name": "Work", "tags": ["witt", "idea"]}
```

A name is one line of at most 100 characters, without spaces around it.
No two views have the same name, whatever its case, unless they come from
two devices that had not synced. There is at least one tag. A bad name or
tag is a 400, and a name that another view has a 409.

### `GET /api/views`

Returns the views as an array, in the order in which they were first
saved.

### `POST /api/views`

Saves a new view: `{"name": "Work", "tags": ["witt", "idea"]}`. Answers
201 with the view.

### `PUT /api/views/{id}`

Gives a view another name and other tags, with the same body. A deleted
view is back with them, in the place it had. Answers 200 with the view,
or 404 if there never was one with the id.

### `DELETE /api/views/{id}`

Deletes a view. Its notes and their tags stay as they are. Answers 204
with no body, also for one that is deleted already, or 404 if there never
was one with the id.

## Tokens

The person makes and revokes API tokens on the page, and takes back the
access of the apps that they have connected. Only a session has
these: with an API token, and in the desktop app, they are not there (404).

### `GET /api/tokens`

Returns the tokens of the person, the newest first:

```json
{
  "tokens": [
    {
      "id": "0193cf5a-7d3e-7c1a-9b61-2f6f1f0a4c11",
      "name": "claude",
      "hint": "M2KD",
      "createdAt": "2026-12-16T10:15:30.000Z",
      "usedAt": "2026-12-16T11:00:00.000Z"
    }
  ],
  "server": false
}
```

A token for a computer that syncs has `"sync": true` too. `hint` is the last
characters of the token. `usedAt` is when it was last
used, to the minute, and is left out if it never was. A connected app has
`expiresAt` too, when its access ends, see Connecting an app; after that it
is not in the list. `server` is true if the person has `WITT_API_TOKEN` too,
which is not in `tokens`, as `WITT_SYNC_TOKEN` is not.

### `POST /api/tokens`

Makes an API token from `{"name": "claude"}` or, on a hosted server, a sync
token from `{"name": "macbook", "sync": true}`. A name has 1 to 64 lowercase
letters, digits or hyphens, and two tokens may have the same, so that a new
one can take the place of an old one without a break. Answers 201 with the
token as in the list and `"token": "witt_..."`, the token itself. witt keeps
only its hash, so no other answer has it.

### `DELETE /api/tokens/{id}`

Revokes the token: the next request with it gets 401. What was done with it
keeps its name. Answers 204 with no body, or 404 for no such token.

## MCP

An agent that speaks the Model Context Protocol can use the notes at
`/mcp`, over Streamable HTTP, on a local or a hosted server. The desktop app
does not have it. It needs an API token, in the same header as `/api`, and
acts as the same program, see API tokens. ChatGPT, which cannot send a fixed
header, gets a token of its own, see Connecting an app. A session does not
open it.

| Tool      | Arguments                                | Gives                             |
| --------- | ---------------------------------------- | --------------------------------- |
| `search`  | `query`, `tags`, both optional           | `notes`: `id`, `title`, `tags`, and `excerpt` if a query found one |
| `read`    | `id`, optional `revision`                | `id`, `revision`, `content`       |
| `history` | `id`                                     | `revisions`: `revision`, `time`, `author`, `reason`, the newest first |
| `create`  | `content`, optional `reason`             | `id`, `revision`                  |
| `patch`   | `id`, `revision`, `edits`, optional `reason` | `id`, `revision`              |
| `write`   | `id`, `revision`, `content`, optional `reason` | `id`, `revision`            |

- The tools follow the rules of the endpoints that do the same. None of them
  deletes a note.
- A shared note from `search` and `read` has `shared_by` and `shared_with`, as
  `sharedBy` and `sharedWith` in Objects. In `history`, `person` is the one whose
  agent the `author` is, if that is another person.
- `id` can also be a link to the note, `witt://notes/<id>`.
- `revision` of `patch` and `write` is the one that the edit started from. If
  the note has another by now, nothing changes and the tool fails, unless
  `write` has the text that is there already. There is no `hash`: on a local
  witt that syncs, an edit can replace a text that a sync has put under the
  same number meanwhile. That text stays in the history.
- What the client can fix is a tool error with a message.
- The server keeps no session, and refuses a batch of requests and a
  request of more than 4 MB.

### Connecting an app

On a hosted server a person can let ChatGPT use the MCP server without
copying a token. It is OAuth 2.1 with a code and PKCE (`S256`), for this one
app: any other needs an API token.

- `/mcp` answers a request without a token that works with 401 and, in
  `WWW-Authenticate`, the address of
  `GET /.well-known/oauth-protected-resource/mcp`, which names the server
  that gives tokens. `GET /.well-known/oauth-authorization-server` says how.
- `GET /oauth/authorize` is the page that asks the person whether the app
  can have access, after they sign in or create an account. Allow and Cancel
  both send them back to the app, with `code` or `error=access_denied`, the
  `state` of the app, and `iss`. A request of another app, or with another
  return address, gets a page with 400 and is sent nowhere.
- `POST /oauth/token` exchanges the code for a token, once. The code works
  for a minute, and a restart of the server or a newer code of the same person
  ends it. Errors have the codes of OAuth, such as
  `{"error": "invalid_grant"}`.
- The token opens `/mcp` and nothing else, and works for 90 days, or until the
  person revokes it in Settings. It cannot be renewed: the app then asks the
  person again. Each connection has its own token.
- What the app does has the author `chatgpt`.

## Events

What the notes and the views are follows from a log of events (see `cli.md`). Another
witt exchanges its events with the hosted server here. Only a sync
token opens these endpoints, not an API token or a session, and only the
hosted server has them.

The server puts the events of a user in one order: each gets a number,
`seq`, from 1, and a random `receipt`, made when the server accepts it.
An event with a number never changes. On start the server numbers the
events that have none, such as those from before, by their time, with a
note's `note.created` before all else about the note and each parent
before its child.

An event:

```json
{
  "id": "0198f0c2-7d1e-7c3a-9a55-0f6f3c1b2a90",
  "parentId": "0198f0c2-1a11-7b0e-8f0a-3b9d2c4e5f61",
  "actor": {"type": "agent", "id": "claude-code"},
  "kind": "note.edited",
  "source": "cli",
  "subjectType": "note",
  "subjectId": "0198f0c2-1a0f-7d52-a1c4-6e8b0d2f4a73",
  "payload": {"revision": 2, "content": "<markdown>", "reason": "why"},
  "createdAt": "2026-12-16T10:15:30.000Z",
  "seq": 12,
  "receipt": "K7M2QXNP4VHD3JZ8T5RBWE6YAC"
}
```

`subjectType` is `note` or `view`. `subjectId` is the permanent id of the
note, not its 6-character id, or the id of the view.
`parentId` is the event that this one follows in its chain: the text of a
note, `note.created` then `note.edited`, or its trash, `note.deleted` and
`note.restored`. It is left out for the first of a chain, and for a
`note.read` and the events of a view, which are in none: the last event of
a view in the order of the server tells what it is. `source` is `cli`, `web`, `api` or `""`.
`actor` is who did it:

| `actor`                                 | Who                             |
| --------------------------------------- | ------------------------------- |
| `{"type": "user", "id": "<uuid>"}`      | A person                        |
| `{"type": "agent", "id": "<name>"}`     | An agent that ran the CLI, or a program with a token of that name |
| `{"type": "agent"}`                     | A program with `WITT_API_TOKEN` |
| `{"type": "witt"}`                      | witt itself, for what sync makes |
| `{"type": "unknown"}`                   | Not known                       |

A name has lowercase letters, digits and hyphens, at most 64.

| `kind`          | `payload`                                        |
| --------------- | ------------------------------------------------ |
| `note.created`  | `short_id`, `revision` (1), `content`, `reason`  |
| `note.edited`   | `revision`, `content`, `reason`                  |
| `note.deleted`  | `{}`                                             |
| `note.restored` | `{}`                                             |
| `note.read`     | `text_event_id`: the event of the text that was read |
| `view.saved`    | `name`, `tags`: separated by commas, as `witt,idea` |
| `view.deleted`  | `{}`                                             |

A log can also have `note.archived` and `note.unarchived`, with `{}`, from a
witt that could archive notes. They change nothing.

A `reason` that is empty is left out.

### `GET /api/events?user=<uuid>&after=<seq>&receipt=<receipt>`

Returns the events that follow the one with the number `after`, in the
order of their numbers:

```json
{"userId": "<uuid>", "events": [], "more": false}
```

`userId` is the token's user. A page has at most 100 events, or about
128 KB of them, but always one if there is one. `more` tells whether there
are events after these: ask again with the `seq` and `receipt` of the
last one. Without `after`, or with 0, the page starts at the first event,
and `receipt` is not read. A server that has no event with this number
and receipt, such as one that was put back from an older copy, answers
409. It then also ends the sharing of all notes of the user and their invitations: with
whom they were shared in the older copy can be out of date, and the witt is about to
give back what was written since. `user` is the account that the sender's database has
joined: if it is another, nothing ends. An `after` that is not a number of 0 or more is a 400.

These are the events of the user's own notes and views. Three more fields are about
shared notes, and are left out where there is nothing to tell:

- `beside` has, by the id of an event, `account`, the person whose agent did it in a
  note of another, and `merged`, true for an edit that was merged with others that
  the one who made it had not seen.
- `people` has the usernames of the people in the page, by their ids.
- `shared` is in the last page, and lists every shared note that the user has:

  ```json
  {
    "id": "<uuid>", "shortId": "7k3mx9", "ownerId": "<uuid>",
    "memberIds": ["<uuid>"], "seq": 12, "receipt": "K7M2QXNP4VHD3JZ8T5RBWE6YAC"
  }
  ```

  `seq` and `receipt` are those of the last event of the note. One that is no
  longer in the list is no longer shared with the user, or with anyone if it is theirs.

### `GET /api/events/{noteId}?after=<seq>&receipt=<receipt>`

Returns the events of one note that another person shares with the user, in the same
form. The numbers are of the log of its owner, so some are missing. It is a 404 for a note
that the user does not have, but a 409 if the note has no event with this number and
receipt: then it may have lost what the user did in the note.

### `POST /api/events`

Gives the server events. The body is `{"userId": "<uuid>", "events":
[...]}`, where `userId` is the account that the sender's database has
joined. If it is not the token's user, the answer is 403 and nothing is
taken. Send at most as many as a page has. `beside` can be there too, as above.

The server takes the events one by one, each on its own, and answers 200
with a result for each, in the order they were sent:

```json
{"results": [{"id": "<event id>", "status": "accepted"}]}
```

| `status`   | The event                                                  |
| ---------- | ---------------------------------------------------------- |
| `accepted` | Is recorded, or was there already with the same content    |
| `stale`    | Does not follow the last one of its chain, or is about a note that the server does not have and is not its `note.created` |
| `taken`    | Makes a note with the short id of another note             |
| `invalid`  | Has a wrong form, such as an unknown kind, source or field, a wrong revision number, blank text or text that is not UTF-8, or the id of another event. `error` says why |

The log is that of the token's user, whatever an event says, but for a note
that another shares with them: its edits and reads go to the log of its owner.
Its other events are `stale` or `invalid` there. `seq`
and `receipt` in a request are not read. The author and source are kept
as sent. A request that breaks off halfway leaves the events already
taken: send them again.
