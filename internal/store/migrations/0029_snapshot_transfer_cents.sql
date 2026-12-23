-- 快照上的显式转入/转出金额，有符号：正数表示自该账户上一份快照以来外部净转入
-- 本账户，负数表示净转出。默认 0 表示没有记录转入转出，老快照的行为完全不变。
-- 只有 Agent 或桌面端显式填写时才写入，用来把「转入/转出」从「涨跌」里拆出来。
ALTER TABLE snapshots ADD COLUMN transfer_cents INTEGER NOT NULL DEFAULT 0;
