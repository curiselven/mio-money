-- 同一笔外部持仓可以拆份关联到多个计划的品种：把唯一键从
-- (external_account_id, code) 扩成四列。SQLite 不能直接改主键，
-- 重建表并原样搬移已有数据。

CREATE TABLE plan_holding_links_new (
    external_account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    code                TEXT NOT NULL CHECK (length(trim(code)) > 0),
    plan_account_id     TEXT NOT NULL REFERENCES plan_accounts(account_id) ON DELETE CASCADE,
    plan_code           TEXT NOT NULL CHECK (length(trim(plan_code)) > 0),
    units               TEXT NOT NULL DEFAULT '0' CHECK (length(trim(units)) > 0),
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    PRIMARY KEY (external_account_id, code, plan_account_id, plan_code)
);

INSERT INTO plan_holding_links_new
    (external_account_id, code, plan_account_id, plan_code, units, created_at, updated_at)
    SELECT external_account_id, code, plan_account_id, plan_code, units, created_at, updated_at
    FROM plan_holding_links;

DROP TABLE plan_holding_links;
ALTER TABLE plan_holding_links_new RENAME TO plan_holding_links;

CREATE INDEX plan_holding_links_by_target ON plan_holding_links(plan_account_id, plan_code);
