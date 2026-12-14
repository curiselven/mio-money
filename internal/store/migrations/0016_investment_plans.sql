-- Investment plans such as E-大 长赢: a plan holds fund items with target 份.
-- 份 are decimal strings (at most two decimals); every money value is integer
-- cents. Manual 份 observations append history; the latest row is current.

CREATE TABLE plans (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (length(trim(name)) > 0),
    base_units TEXT NOT NULL DEFAULT '150' CHECK (length(trim(base_units)) > 0),
    unit_cents INTEGER NOT NULL DEFAULT 100000 CHECK (unit_cents > 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE plan_items (
    id           TEXT PRIMARY KEY,
    plan_id      TEXT NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
    code         TEXT NOT NULL CHECK (length(trim(code)) > 0),
    name         TEXT NOT NULL CHECK (length(trim(name)) > 0),
    target_units TEXT NOT NULL DEFAULT '0' CHECK (length(trim(target_units)) > 0),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    UNIQUE (plan_id, code)
);

CREATE INDEX plan_items_by_plan ON plan_items(plan_id, created_at);

-- 手工登记的「我的份数」是不可变观测：当前值取最近一条（rowid 最大）。
CREATE TABLE plan_unit_entries (
    id           TEXT PRIMARY KEY,
    plan_item_id TEXT NOT NULL REFERENCES plan_items(id) ON DELETE CASCADE,
    units        TEXT NOT NULL CHECK (length(trim(units)) > 0),
    note         TEXT NOT NULL DEFAULT '',
    recorded_at  TEXT NOT NULL
);

CREATE INDEX plan_unit_entries_current ON plan_unit_entries(plan_item_id, recorded_at DESC);

-- 外部账户持仓按 账户 + 基金代码 关联。units 是主人确认的份数（投入本金
-- 口径）；每个外部持仓最多属于一个品种。
CREATE TABLE plan_holding_links (
    id           TEXT PRIMARY KEY,
    plan_item_id TEXT NOT NULL REFERENCES plan_items(id) ON DELETE CASCADE,
    account_id   TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    code         TEXT NOT NULL CHECK (length(trim(code)) > 0),
    units        TEXT NOT NULL CHECK (length(trim(units)) > 0),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    UNIQUE (account_id, code)
);

CREATE INDEX plan_holding_links_by_item ON plan_holding_links(plan_item_id);
