-- 长赢-S 这类账户没有总份数上限，所以基准份数可以留空。SQLite 不能直接
-- 去掉 NOT NULL，这里重建表并原样搬移已有数据。NULL 表示不设基准份数。

CREATE TABLE plan_accounts_new (
    account_id TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    base_units TEXT CHECK (base_units IS NULL OR length(trim(base_units)) > 0),
    unit_cents INTEGER NOT NULL DEFAULT 100000 CHECK (unit_cents > 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

INSERT INTO plan_accounts_new(account_id, base_units, unit_cents, created_at, updated_at)
    SELECT account_id, base_units, unit_cents, created_at, updated_at FROM plan_accounts;

DROP TABLE plan_accounts;
ALTER TABLE plan_accounts_new RENAME TO plan_accounts;
