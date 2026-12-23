# witt HTTP API

The JSON API that `witt serve` gives under `/api`. The web page uses it,
and so can a program, such as an agent's adapter. `internal/server`
tests check it.

## Access

Every person has an account: a username and a password. The local
server, `witt serve`, and the hosted one both require signing in. Only
the desktop app does not: it shows the notes of the user of the
installation in its own window, with no port.

Each request sees and changes only the notes of its user. A note of
another user is answered as one that does not exist (404), and two users
may have notes with the same id.

### Accounts

- `GET /signup` and `POST /signup` are the page and the form that make an
  account from `username` and `password`, and sign the person in. A
  username has 1 to 39 lowercase letters, digits or hyphens, with no
  hyphen at either end or two in a row, and a few names that are paths
  of the server are not given (`api`, `login`, `signup`, `logout` and
  others). Uppercase letters are made lowercase. A password has at least
  15 characters. Anyone who reaches the server can sign up.
- `GET /login` and `POST /login` are the sign-in page and form. A wrong
  username or password gets the same answer, 401, which does not say
  which.
- `POST /logout` ends the session and sends the person to `/login`. The
  session's cookie does not work again.
- A person who is signed in and opens `/login` or `/signup` is sent to
  `/`.
- A page without a session is sent to `/login`. The API and any request
  that is not a `GET` get 401.
- After 10 failed sign-ins within a minute for one username from one
  address, that address is refused for that username with 429 and
  `Retry-After: 60`. Sign-ups from one address are counted the same way.
  Other addresses, and other usernames from that address, are not
  affected.
- A session lasts 24 hours. The cookie is `HttpOnly` and
  `SameSite=Lax`.

The first time witt runs on a computer, it makes a user without a
password for the CLI and the desktop app. On the local server, a sign-up
from the same computer (a loopback address) gives that user the chosen
username and password, if it has none yet, so that the notes made with
the CLI are the account's. A sign-up from another address makes a new
account. The hosted server never does this.

### The local server

Its default address is loopback, which only this computer can reach. A
request is refused with 403 unless its `Host` is `localhost` or an IP
address. The session cookie is `witt_session`, without `Secure`, so that
signing in works over http. There is no trash.

### The hosted server

`WITT_PUBLIC_HOST` alone makes `witt serve` hosted. These environment
variables are for it:

| Variable              | What it is                                              |
| --------------------- | ------------------------------------------------------- |
| `WITT_PUBLIC_HOST`    | The domain name it serves, such as `witt.example.com`   |
| `WITT_LOGIN_USER`     | Optional: the username for the installation's user      |
| `WITT_LOGIN_PASSWORD` | Optional: its password, at least 15 characters          |
| `WITT_API_TOKEN`      | Optional: the token for programs, at least 32 printable ASCII characters without spaces |

`WITT_LOGIN_USER` and `WITT_LOGIN_PASSWORD` go together. They only give
the user of the installation, the one the CLI uses, a username and a
password while it has none, as a sign-up would: the notes that exist
stay with it. When it has a password already, the variables are not
read, and `witt serve` prints a warning. They are how an existing hosted
witt keeps its sign-in, and how a new one gets its first account. Anyone
else signs up on the page.

A hosted server answers only requests whose `Host` is
`WITT_PUBLIC_HOST`, and refuses any other with 403. The session cookie is
`__Host-witt_session`, with `Secure`. The client's address, for the
limit on attempts, is the last entry of `X-Forwarded-For`, which the
proxy writes. Answers have `Cache-Control: no-store`.

### The API token

A program sends the token in every request instead of a session:

```
Authorization: Bearer <WITT_API_TOKEN>
```

Make the token random, such as with `openssl rand -hex 32`: wrong tokens
are not counted, so only its length keeps it from being guessed. There
is one token, and it belongs to the user of the installation: a request
with it acts as that user and sees only that user's notes. If
`WITT_API_TOKEN` is not set, no token works.

- A request with an `Authorization` header is judged by that header
  alone, even if it has a session cookie too. If the header is not
  `Bearer` with the token, the answer is 401 with
  `WWW-Authenticate: Bearer realm="witt"`.
- A request with neither the header nor a session gets 401.
- The token works only under `/api`, not for the page.
- Revisions made with the token have the source `api` and an agent
  without a name as the author. Those made through the page have `web`
  and the person.
- A write request whose `Origin` or `Sec-Fetch-Site` header says it
  comes from another site gets 403. A program should send neither.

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
| 403    | A host or an origin that is not allowed                     |
| 404    | No such note or revision, or no such path                   |
| 405    | A method that the path does not have                        |
| 409    | The note was changed after the revision the edit started from |
| 415    | A body that is not `application/json`                       |
| 500    | Something failed on the server                              |
| 429    | Too many failed sign-ins or sign-ups (the pages only)        |
| 503    | The session could not be checked (sign-in only)             |

- A note id is the 6-character id, such as `7k3mx9`, exactly as written.
- Times are UTC in the form `2026-12-16T10:15:30.000Z`.
- Tags are lowercase, without `#`. They are written in the content as
  `#tag`, and the server finds them there: no request sends them apart.
- A note's title is the first non-blank line of its content, without its
  leading `#`s.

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

A summary in the trash, or in the list that includes deleted notes, has
one more field, `"deletedAt": "2026-12-16T10:15:30.000Z"`: when the note
was deleted, or `null` for a live note.

`Note` is a `NoteSummary` with `"content": "<markdown>"`.

`RevisionSummary`:

```json
{
  "number": 2,
  "reason": "why it changed",
  "source": "api",
  "createdAt": "2026-12-16T10:15:30.000Z",
  "length": 120
}
```

`reason` is `""` if none was given. `source` is `cli`, `web`, `api`, or
`""` for revisions made before it was recorded. `length` is that of the
content, in characters.

`Revision` is a `RevisionSummary` with the note as it was in it:
`title`, `tags` and `content`.

## Endpoints

### `GET /api/notes?q=<text>&tags=<a,b>`

Searches the notes and returns an array of `NoteSummary`, the most
recently updated first. Both parameters are optional; without them, all
notes are returned.

- `q` keeps the notes whose text has it, in any case. It is plain text,
  not a pattern.
- `tags` is a comma-separated list, without `#`, and keeps the notes that
  have all of them. A value that cannot be a tag is a 400.
- `deleted=include` lists the notes in the trash too, each summary with
  `deletedAt` (`null` for a live note). It is what another witt reads to
  sync. Without it, deleted notes are left out and summaries have no
  `deletedAt`. Any other value of `deleted` is a 400.

A deleted note is left out of every list and search. Reading it, its
history or a revision, writing or patching it, answer 404 as for an unknown id.

### `POST /api/notes`

Makes a note. The body is `{"content": "<markdown>", "reason": "<why>"}`;
`reason` is optional. Leave `tags` out of the body, even empty: tags are
written in the content as `#tag`, and a body with them gets 400. Answers
201 with the `Note`.

### `GET /api/notes/{id}`

Returns the `Note`.

### `PUT /api/notes/{id}`

Replaces the whole content. The body is
`{"content": "<markdown>", "reason": "<why>", "revision": <n>, "hash":
"<hash>"}`, where `revision` and `hash` are those of the note the edit
started from, as `GET` gave them. `revision` is required. `hash` is
optional, but send it to a local witt that syncs: a sync that resolves a
conflict can put another text under the same revision number. A body with
`tags` gets 400, as for `POST`. If the note has another revision or text
by now, nothing changes and the answer is 409: read it again and redo the
edit. Answers 200 with the `Note` as it is after the write. Content that
does not differ makes no revision. If the content is already what is
sent, the answer is 200 whatever the revision and hash, so a repeated
request is safe.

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
reason; a patch that would leave an empty note also answers 400.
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

### `GET /api/notes/{id}/history`

Returns all revisions with their content, the oldest first, as an array of
`{"number": 1, "content": "<markdown>", "reason": "", "source": "cli",
"actor": {"type": "agent", "id": "claude-code"}, "createdAt":
"2026-12-16T10:15:30.000Z"}`. One witt reads it from another to sync.
Answers 404 for an unknown note.

`actor` is who made the revision:

| `actor`                                 | Who                             |
| --------------------------------------- | ------------------------------- |
| `{"type": "user", "id": "<uuid>"}`      | The person                      |
| `{"type": "agent", "id": "<name>"}`     | An agent that ran the CLI       |
| `{"type": "agent"}`                     | A program with the API token    |
| `{"type": "witt"}`                      | witt itself, for what sync makes |
| `{"type": "unknown"}`                   | Not known                       |

A name has lowercase letters, digits and hyphens, at most 64.

The author in a request is recorded as the sender says and is not
checked, but for the person the id of the token's owner is recorded.

### `POST /api/notes/{id}/revisions`

Adds revisions that another witt made, as it reads them from `GET
/api/notes/{id}/history`. The body is `{"after": <m>, "revisions": [{"number":
<m+1>, "content": "<markdown>", "reason": "", "source": "cli", "createdAt":
"2026-12-16T10:15:30.000Z"}, ...]}`. The revisions keep their content
exactly as sent, and their reason, source and time, and are numbered
`m+1`, `m+2` and so on. Each may have an `actor`, which is kept too.
Without one it gets the one that its source tells: `web` the person,
`api` an agent without a name, otherwise unknown. `after` is the
revision that the note has now. If `after` is 0, the note is made, with
`id` as its id, which must be a short id. Answers 201 with the `Note` when
it made the note, 200 when it added to one. The answer is 400 for an id
that is not a short id, no revisions, numbers that do not follow `after`,
an unknown `source` or `actor`, a `createdAt` that is not a date in this
form, or blank content, and 409 if the note is not at revision `after` (a
missing note is at 0) or the id is taken by another note.

### `GET /api/notes/{id}/revisions/{number}`

Returns the `Revision` with that number. To bring it back, `PUT` its
content.

### `GET /api/user`

Returns `{"username": "local", "trash": false, "signOut": false}`, the owner
of the notes. `trash` tells whether this API deletes and restores notes: see
below. `signOut` is true for a signed-in session, which `POST /logout` ends,
and false with the API token and in the desktop app, which has no sign-in.

## Trash

Only the API for a signed-in session on a hosted server has these
endpoints. With the API token, on a local server and in the desktop app, they do not
exist: `DELETE /api/notes/{id}` is a 405, the others a 404, and `trash`
in `GET /api/user` is `false`.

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
