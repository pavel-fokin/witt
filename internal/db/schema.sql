CREATE TABLE users (
    id          TEXT    PRIMARY KEY,           -- UUIDv7
    username    TEXT    NOT NULL UNIQUE,
    password_hash TEXT,                        -- PHC string, NULL: cannot sign in
    created_at  TEXT    NOT NULL
) STRICT;

-- The notes as they are now. The same state is also the last revision.
CREATE TABLE notes (
    id          TEXT    PRIMARY KEY,           -- UUIDv7, never shown
    short_id    TEXT    NOT NULL,              -- the id people and agents use, unique for a user
    user_id     TEXT    NOT NULL REFERENCES users (id),
    revision    INTEGER NOT NULL,
    slug        TEXT,                          -- no longer written or read
    tags        TEXT    NOT NULL DEFAULT '[]', -- JSON, the tags found in the content
    links       TEXT    NOT NULL DEFAULT '[]', -- JSON, the short ids of the notes the content links to
    content     TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    deleted_at  TEXT,                          -- when the note went to the trash, NULL if live
    UNIQUE (user_id, slug),
    UNIQUE (user_id, short_id)
) STRICT;

-- Every state a note has had. Rows are only added.
CREATE TABLE revisions (
    note_id     TEXT    NOT NULL REFERENCES notes (id),
    revision    INTEGER NOT NULL,
    slug        TEXT,                  -- as in notes
    tags        TEXT    NOT NULL,      -- as in notes
    content     TEXT    NOT NULL,
    reason      TEXT,
    source      TEXT,                  -- where the change came from, NULL if unknown
    created_at  TEXT    NOT NULL,
    PRIMARY KEY (note_id, revision)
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
