CREATE TABLE users (
    id          TEXT    PRIMARY KEY,           -- UUIDv7
    username    TEXT    NOT NULL UNIQUE,
    password_hash TEXT,                        -- PHC string, NULL: cannot sign in
    created_at  TEXT    NOT NULL
) STRICT;

-- The log of what was done. What the notes are follows from it. Rows are only
-- added, but for a conflict in sync, which takes local edits out.
CREATE TABLE events (
    id           TEXT    PRIMARY KEY,          -- UUIDv7
    user_id      TEXT    NOT NULL REFERENCES users (id), -- whose log it is
    parent_id    TEXT    UNIQUE,               -- the event this one follows, NULL for the first
    actor        TEXT    NOT NULL,             -- JSON: who did it
    kind         TEXT    NOT NULL,
    source       TEXT,                         -- where the change came from, NULL if unknown
    subject_type TEXT    NOT NULL,             -- note
    subject_id   TEXT    NOT NULL,             -- UUID of the object
    payload      TEXT    NOT NULL,             -- JSON, by kind
    created_at   TEXT    NOT NULL              -- when it was done, by the clock there
) STRICT;
CREATE INDEX events_subject ON events (user_id, subject_type, subject_id);

-- The notes as their events give them. Only recording an event writes here.
CREATE TABLE notes (
    id             TEXT    PRIMARY KEY,           -- UUIDv7, never shown
    short_id       TEXT    NOT NULL,              -- the id people and agents use, unique for a user
    user_id        TEXT    NOT NULL REFERENCES users (id),
    revision       INTEGER NOT NULL,
    tags           TEXT    NOT NULL DEFAULT '[]', -- JSON, the tags found in the content
    links          TEXT    NOT NULL DEFAULT '[]', -- JSON, the short ids of the notes the content links to
    content        TEXT    NOT NULL,
    updated_at     TEXT    NOT NULL,
    trashed_at     TEXT,                          -- when the note went to the trash, NULL if live
    text_event_id  TEXT    NOT NULL,              -- the last event of the note's text
    trash_event_id TEXT,                          -- the last event of its trash, NULL if never deleted
    UNIQUE (user_id, short_id)
) STRICT;

-- The one user that this installation opens for.
CREATE TABLE installation (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    user_id     TEXT    NOT NULL REFERENCES users (id)
) STRICT;

-- Sign-ins. Expired ones are removed at the next sign-in.
CREATE TABLE sessions (
    token_hash  BLOB    PRIMARY KEY,           -- SHA-256 of the token, which is only in the cookie
    user_id     TEXT    NOT NULL REFERENCES users (id),
    expires_at  TEXT    NOT NULL
) STRICT;

-- Tokens of the API.
CREATE TABLE tokens (
    token_hash  BLOB    PRIMARY KEY,           -- SHA-256 of the token
    user_id     TEXT    NOT NULL REFERENCES users (id),
    created_at  TEXT    NOT NULL
) STRICT;
