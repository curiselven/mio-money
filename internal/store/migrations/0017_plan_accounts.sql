-- 长赢份数挂在现有且慢持仓上：一个长赢账户本身就是一个计划，不再单独维护
-- 「计划 / 品种」列表。份数是 decimal 字符串（最多两位小数），金额是整数分。
--
-- 0016 的计划表是另一套手工录入的品种列表，主人从未建立过数据；0017 直接
-- 替换它们，避免两套模型并存。

DROP TABLE IF EXISTS plan_holding_links;
DROP TABLE IF EXISTS plan_unit_entries;
DROP TABLE IF EXISTS plan_items;
DROP TABLE IF EXISTS plans;

-- 标记某个现有账户是长赢计划账户。基准份数和每份金额属于账户级配置。
CREATE TABLE plan_accounts (
    account_id TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    base_units TEXT NOT NULL DEFAULT '150' CHECK (length(trim(base_units)) > 0),
    unit_cents INTEGER NOT NULL DEFAULT 100000 CHECK (unit_cents > 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

-- E 大目标份数，按 (长赢账户, 基金代码) 存。name 可空，显示时回退到快照名称。
CREATE TABLE plan_targets (
    account_id   TEXT NOT NULL REFERENCES plan_accounts(account_id) ON DELETE CASCADE,
    code         TEXT NOT NULL CHECK (length(trim(code)) > 0),
    name         TEXT NOT NULL DEFAULT '',
    target_units TEXT NOT NULL DEFAULT '0' CHECK (length(trim(target_units)) > 0),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    PRIMARY KEY (account_id, code)
);

-- 主人手填的「且慢份数」，按 (账户, 基金代码) 存，与快照无关：每晚新快照
-- 不会覆盖或丢失份数，只保留最近一次值及修改时间。
CREATE TABLE plan_units (
    account_id TEXT NOT NULL REFERENCES plan_accounts(account_id) ON DELETE CASCADE,
    code       TEXT NOT NULL CHECK (length(trim(code)) > 0),
    units      TEXT NOT NULL DEFAULT '0' CHECK (length(trim(units)) > 0),
    note       TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (account_id, code)
);

-- 外部账户持仓（账户 + 基金代码）关联到某个长赢账户的某个品种，并带自己的
-- 份数。每个外部持仓最多关联一个品种。plan_code 默认等于 code，也允许
-- 同一只基金在两个账户里使用不同代码。
CREATE TABLE plan_holding_links (
    external_account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    code                TEXT NOT NULL CHECK (length(trim(code)) > 0),
    plan_account_id     TEXT NOT NULL REFERENCES plan_accounts(account_id) ON DELETE CASCADE,
    plan_code           TEXT NOT NULL CHECK (length(trim(plan_code)) > 0),
    units               TEXT NOT NULL DEFAULT '0' CHECK (length(trim(units)) > 0),
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    PRIMARY KEY (external_account_id, code)
);

CREATE INDEX plan_holding_links_by_target ON plan_holding_links(plan_account_id, plan_code);
