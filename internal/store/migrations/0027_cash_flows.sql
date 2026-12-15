-- 家庭收支记录。月度汇总版先按「一条记录一笔」保存：month 是汇总归属月，
-- occurred_on 留给以后逐笔流水和 CSV 导入。member 保存成员显示名，与
-- accounts.owner 和 family_members.name 保持一致；重命名成员时一起更新。
-- direction 的 transfer 表示家庭内部转账，汇总时绝不计入收入、支出和结余。
-- 金额一律用整数分，必须为正数。

CREATE TABLE cash_flows (
    id           TEXT PRIMARY KEY CHECK (length(trim(id)) > 0),
    month        TEXT NOT NULL CHECK (month GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]'
                                      AND substr(month, 6, 2) BETWEEN '01' AND '12'),
    occurred_on  TEXT,
    member       TEXT NOT NULL CHECK (length(trim(member)) > 0),
    direction    TEXT NOT NULL CHECK (direction IN ('income', 'expense', 'transfer')),
    category     TEXT NOT NULL CHECK (length(trim(category)) > 0),
    amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
    note         TEXT NOT NULL DEFAULT '',
    source       TEXT NOT NULL CHECK (length(trim(source)) > 0),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE INDEX cash_flows_month ON cash_flows(month);
CREATE INDEX cash_flows_member ON cash_flows(member COLLATE NOCASE);
CREATE INDEX cash_flows_direction ON cash_flows(direction);
