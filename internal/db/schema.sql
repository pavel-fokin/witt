CREATE TABLE users (
    id          TEXT    PRIMARY KEY,           -- UUIDv7
    username    TEXT    NOT NULL UNIQUE,
    password_hash TEXT,                        -- PHC string, NULL: cannot sign in
    created_at  TEXT    NOT NULL
) STRICT;

-- The log of what was done. What the notes and the saved views are follows from
-- it. Rows are only added, but for a conflict in sync, which takes local edits
-- out.
CREATE TABLE events (
    id           TEXT    PRIMARY KEY,          -- UUIDv7
    user_id      TEXT    NOT NULL REFERENCES users (id), -- whose log it is
    parent_id    TEXT    UNIQUE,               -- the event this one follows, NULL for the first
    actor        TEXT    NOT NULL,             -- JSON: who did it
    kind         TEXT    NOT NULL,
    source       TEXT,                         -- where the change came from, NULL if unknown
    subject_type TEXT    NOT NULL,             -- note or view
    subject_id   TEXT    NOT NULL,             -- UUID of the object
    payload      TEXT    NOT NULL,             -- JSON, by kind
    created_at   TEXT    NOT NULL,             -- when it was done, by the clock there
    seq          INTEGER,                      -- its place in the order that the hosted witt gives, NULL until it has
    receipt      TEXT                          -- random, made each time the hosted witt accepts the event
) STRICT;
CREATE INDEX events_subject ON events (user_id, subject_type, subject_id);
CREATE UNIQUE INDEX events_seq ON events (user_id, seq);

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
    archived_at    TEXT,                          -- when the person archived the note, NULL if in use
    text_event_id  TEXT    NOT NULL,              -- the last event of the note's text
    trash_event_id TEXT,                          -- the last event of its trash, NULL if never deleted
    archive_event_id TEXT,                        -- the last event of its archive, NULL if never archived
    UNIQUE (user_id, short_id)
) STRICT;

-- The one user that this installation opens for.
CREATE TABLE installation (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    user_id     TEXT    NOT NULL REFERENCES users (id),
    sync        TEXT    NOT NULL DEFAULT 'new', -- with the exchange of events: new, joined, or old from before it
    resets      INTEGER NOT NULL DEFAULT 0      -- how many times the numbers of the events were cleared
) STRICT;

-- Sign-ins. Expired ones are removed at the next sign-in.
CREATE TABLE sessions (
    token_hash  BLOB    PRIMARY KEY,           -- SHA-256 of the token, which is only in the cookie
    user_id     TEXT    NOT NULL REFERENCES users (id),
    expires_at  TEXT    NOT NULL
) STRICT;

-- Tokens that programs send. A user has one from the environment for each scope,
-- without a name, and any number that they made for the API, with one.
CREATE TABLE tokens (
    token_hash  BLOB    PRIMARY KEY,           -- SHA-256 of the token
    user_id     TEXT    NOT NULL REFERENCES users (id),
    created_at  TEXT    NOT NULL,
    scope       TEXT    NOT NULL DEFAULT 'api', -- what it opens: api the notes, sync the events
    id          TEXT,                          -- UUIDv7, NULL as the next three for one from the environment
    name        TEXT,                          -- of the agent that has it, the author of what it does; not unique
    hint        TEXT,                          -- the last characters of the token, to tell two of a name apart
    used_at     TEXT                           -- when it was last used, about, NULL if never
) STRICT;
