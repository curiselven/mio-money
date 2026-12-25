-- 周期计划：每月固定日自动生成一次转入（deposit）或内部转账（transfer）。
-- 计划只描述规则；每次真正写出的快照、转账和月度执行记录分开保存，
-- 编辑或删除计划不会改动已经生成的历史。

CREATE TABLE recurring_plans (
    id              TEXT PRIMARY KEY CHECK (length(trim(id)) > 0),
    name            TEXT NOT NULL CHECK (length(trim(name)) > 0),
    kind            TEXT NOT NULL CHECK (kind IN ('transfer', 'deposit')),
    from_account_id TEXT REFERENCES accounts(id),
    to_account_id   TEXT NOT NULL REFERENCES accounts(id),
    amount_cents    INTEGER NOT NULL CHECK (amount_cents > 0),
    day_of_month    INTEGER NOT NULL CHECK (day_of_month BETWEEN 1 AND 28),
    start_month     TEXT NOT NULL CHECK (start_month GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]'),
    active          INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    note            TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    CHECK (kind = 'deposit' OR (from_account_id IS NOT NULL AND length(trim(from_account_id)) > 0)),
    CHECK (kind <> 'transfer' OR from_account_id <> to_account_id)
);

-- 同一计划同一月份只允许一条执行记录（幂等）。plan_id 故意不设外键，
-- 并冗余保存 plan_name / kind / amount_cents，删除计划后历史记录仍可读。
-- status 只保存生成时的 confirmed/pending 和终态 skipped/failed/undone；
-- 关联了 transfer_id 或 snapshot_id 的记录在读取时按转账/快照当前状态推导，
-- 因此确认、拒绝、撤销后列表立即反映。
CREATE TABLE recurring_plan_runs (
    id           TEXT PRIMARY KEY CHECK (length(trim(id)) > 0),
    plan_id      TEXT NOT NULL CHECK (length(trim(plan_id)) > 0),
    plan_name    TEXT NOT NULL DEFAULT '',
    kind         TEXT NOT NULL CHECK (kind IN ('transfer', 'deposit')),
    month        TEXT NOT NULL CHECK (month GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]'),
    as_of        TEXT NOT NULL CHECK (length(as_of) = 10),
    amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
    status       TEXT NOT NULL CHECK (status IN ('pending', 'confirmed', 'skipped', 'failed', 'undone', 'rejected', 'partial')),
    reason       TEXT NOT NULL DEFAULT '',
    transfer_id  TEXT REFERENCES transfers(id),
    snapshot_id  TEXT REFERENCES snapshots(id),
    created_at   TEXT NOT NULL,
    UNIQUE (plan_id, month),
    CHECK (transfer_id IS NULL OR snapshot_id IS NULL)
);

CREATE INDEX recurring_plan_runs_by_month ON recurring_plan_runs(month DESC, created_at DESC, id);
CREATE INDEX recurring_plan_runs_by_plan ON recurring_plan_runs(plan_id, month DESC);
