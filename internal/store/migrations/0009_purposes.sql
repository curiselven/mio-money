CREATE TABLE purposes (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (length(trim(name)) > 0),
    target_cents INTEGER CHECK (target_cents > 0)
);

INSERT INTO purposes (id, name) VALUES
    ('emergency', '应急金'), ('investment', '长期投资'), ('retirement', '养老'),
    ('education', '子女教育'), ('daily', '日常开销'), ('unclassified', '未分类');

ALTER TABLE accounts ADD COLUMN purpose_id TEXT DEFAULT 'unclassified' REFERENCES purposes(id) ON DELETE SET DEFAULT;
UPDATE accounts SET purpose_id = NULL WHERE parent_id IS NOT NULL;

CREATE VIEW accounts_with_purpose AS
SELECT a.*,
       COALESCE(a.purpose_id, parent.purpose_id, 'unclassified') AS effective_purpose_id,
       a.parent_id IS NOT NULL AND a.purpose_id IS NULL AS inherits_purpose,
       COALESCE(parent.purpose_id, 'unclassified') AS parent_purpose_id,
       COALESCE(parent.archived, 0) AS parent_archived
FROM accounts a LEFT JOIN accounts parent ON parent.id = a.parent_id;

-- Keep the submitted before/after preview even after a purpose is renamed or deleted.
CREATE TABLE purpose_changes (
    id          TEXT PRIMARY KEY,
    preview     TEXT NOT NULL,
    status      TEXT NOT NULL CHECK (status IN ('pending', 'confirmed', 'rejected')),
    created_at  TEXT NOT NULL,
    resolved_at TEXT,
    reason      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX purpose_changes_pending ON purpose_changes(created_at) WHERE status = 'pending';
