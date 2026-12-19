# witt HTTP API

The JSON API that `witt serve` gives under `/api`. The web page uses it,
and so can a program, such as an agent's adapter. `internal/server`
tests check it.

## Access

A local server, one without the settings below, needs no credentials.
Its default address is loopback, which only this computer can reach. A
request is refused with 403 unless its `Host` is `localhost` or an IP
address.

A hosted server has these environment variables:

| Variable              | What it is                                              |
| --------------------- | ------------------------------------------------------- |
| `WITT_PUBLIC_HOST`    | The domain name it serves, such as `witt.example.com`   |
| `WITT_LOGIN_USER`     | The username of the web sign-in                         |
| `WITT_LOGIN_PASSWORD` | The password, at least 15 characters                    |
| `WITT_API_TOKEN`      | Optional: the token for programs, at least 32 printable ASCII characters without spaces |

The first three go together. The token needs them too. Make the token
random, such as with `openssl rand -hex 32`: wrong tokens are not
counted, so only its length keeps it from being guessed. If the settings
are incomplete or invalid, `witt serve` does not start.

A hosted server answers only requests whose `Host` is
`WITT_PUBLIC_HOST`, and refuses any other with 403. The page signs in
with a form and keeps a session in a cookie. A program sends the token
in every request instead:

```
Authorization: Bearer <WITT_API_TOKEN>
```

- A request with an `Authorization` header is judged by that header
  alone, even if it has a session cookie too. If the header is not
  `Bearer` with the token, or no token is set, the answer is 401 with
  `WWW-Authenticate: Bearer realm="witt"`.
- A request with neither the header nor a session gets 401.
- The token works only under `/api`, not for the page.
- Revisions made with the token have the source `api`. Those made
  through the page have `web`.
- A write request whose `Origin` or `Sec-Fetch-Site` header says it
  comes from another site gets 403. A program should send neither.
- Answers have `Cache-Control: no-store`.

## Conventions

- Bodies are JSON. A request with a body must have
  `Content-Type: application/json`, or it gets 415.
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
history or a revision, and updating it, answer 404 as for an unknown id.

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
edit. Answers 200 with the `Note` as it is after the update. Content that
does not differ makes no revision. If the content is already what is
sent, the answer is 200 whatever the revision and hash, so a repeated
request is safe.

### `GET /api/notes/{id}/revisions`

Returns an array of `RevisionSummary`, the newest first.

### `GET /api/notes/{id}/history`

Returns all revisions with their content, the oldest first, as an array of
`{"number": 1, "content": "<markdown>", "reason": "", "source": "cli",
"createdAt": "2026-12-16T10:15:30.000Z"}`. One witt reads it from another
to sync. Answers 404 for an unknown note.

### `POST /api/notes/{id}/revisions`

Adds revisions that another witt made, as it reads them from `GET
/api/notes/{id}/history`. The body is `{"after": <m>, "revisions": [{"number":
<m+1>, "content": "<markdown>", "reason": "", "source": "cli", "createdAt":
"2026-12-16T10:15:30.000Z"}, ...]}`. The revisions keep their content
exactly as sent, and their reason, source and time, and are numbered `m+1`, `m+2` and so on. `after` is the
revision that the note has now. If `after` is 0, the note is made, with
`id` as its id, which must be a short id. Answers 201 with the `Note` when
it made the note, 200 when it added to one. The answer is 400 for an id
that is not a short id, no revisions, numbers that do not follow `after`,
an unknown `source`, a `createdAt` that is not a date in this form, or
blank content, and 409 if the note is not at revision `after` (a
missing note is at 0) or the id is taken by another note.

### `GET /api/notes/{id}/revisions/{number}`

Returns the `Revision` with that number. To bring it back, `PUT` its
content.

### `GET /api/user`

Returns `{"username": "local", "trash": false}`, the owner of the notes.
`trash` tells whether this API deletes and restores notes: see below.

## Trash

Only the API for a signed-in session on a hosted server has these
endpoints. With the API token, and on a local server, they do not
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
