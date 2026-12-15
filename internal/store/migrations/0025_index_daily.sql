-- 指数历史日线由 Agent 采集后经 MCP 写入，用于计算近 5 年回撤、区间位置和低点区域。
-- 按 (指数名称, 交易日) 唯一，同一天重复写入覆盖原行，历史按交易日自然累积。
-- index_name 与 plan_fund_indexes.index_name 的字符串一致，但不设外键：
-- 和 index_quotes 一样是按名称保存的全局数据。

CREATE TABLE index_daily (
    index_name TEXT NOT NULL CHECK (length(trim(index_name)) > 0),
    trade_date TEXT NOT NULL,
    close      REAL NOT NULL CHECK (close >= 0),
    source     TEXT NOT NULL CHECK (length(trim(source)) > 0),
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (index_name, trade_date)
);
