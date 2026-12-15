-- 家庭成员登记表。账户上的 owner 列保留成员显示名，作为 MCP、导入和备份
-- 的既有接口；成员表是选择器、总览切换和重命名/删除的权威列表。
-- 先登记已有账户上的 owner（按最早创建时间稳定排序），再补上「我」。

CREATE TABLE family_members (
    id         TEXT PRIMARY KEY CHECK (length(trim(id)) > 0),
    name       TEXT NOT NULL CHECK (length(trim(name)) > 0),
    position   INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX family_members_name_unique ON family_members(name COLLATE NOCASE);

WITH existing AS (
    SELECT MIN(trim(owner)) AS name, MIN(created_at) AS first_created
    FROM accounts
    WHERE trim(owner) <> ''
    GROUP BY lower(trim(owner))
), ordered AS (
    SELECT name, ROW_NUMBER() OVER (ORDER BY first_created, lower(name)) - 1 AS position
    FROM existing
)
INSERT OR IGNORE INTO family_members(id, name, position, created_at, updated_at)
SELECT 'mem_' || lower(hex(randomblob(8))), name, position,
       strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
FROM ordered;

INSERT OR IGNORE INTO family_members(id, name, position, created_at, updated_at)
SELECT 'mem_' || lower(hex(randomblob(8))), '我',
       COALESCE((SELECT MAX(position) + 1 FROM family_members), 0),
       strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM family_members WHERE name = '我' COLLATE NOCASE);
