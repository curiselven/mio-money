-- Additive only: dropping this table returns a database to the pre-grant
-- layout, so an older binary can still open it after the grants table is
-- removed. The token file is left in place for the same reason.
CREATE TABLE IF NOT EXISTS grants (
    id             TEXT PRIMARY KEY,
    label          TEXT NOT NULL,
    client_kind    TEXT NOT NULL CHECK (client_kind IN ('claude_code','codex','orca','other')),
    token_hash     TEXT NOT NULL UNIQUE,
    client_name    TEXT NOT NULL DEFAULT '',
    client_version TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    last_seen_at   TEXT,
    revoked_at     TEXT
);
