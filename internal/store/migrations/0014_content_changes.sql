CREATE TABLE content_changes (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('create','update')),
    path TEXT NOT NULL,
    target_status TEXT NOT NULL,
    vault TEXT NOT NULL,
    original_hash TEXT NOT NULL,
    before_body TEXT,
    after_body TEXT,
    reason TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','confirmed','rejected','expired')),
    created_at TEXT NOT NULL,
    reviewed_at TEXT,
    reject_reason TEXT
);
