-- 指数行情由 Agent 采集后经 MCP 写入，Mio 只存、校验和展示。
-- 按 (指数名称, 数据日期) 唯一，每个指数每天一行，历史自然累积。
-- index_name 与 plan_fund_indexes.index_name 的字符串一致，但不设外键：
-- set_fund_index 可以随时改跟踪指数，行情是按名称保存的全局数据。
-- 债券、原油、黄金等指数可能没有估值指标，close 和各估值字段都可为空。

CREATE TABLE index_quotes (
    index_name       TEXT NOT NULL CHECK (length(trim(index_name)) > 0),
    as_of            TEXT NOT NULL,
    close            REAL,
    change_pct       REAL,
    pe_ttm           REAL,
    pb               REAL,
    pe_percentile_3y REAL CHECK (pe_percentile_3y IS NULL OR (pe_percentile_3y >= 0 AND pe_percentile_3y <= 100)),
    source           TEXT NOT NULL CHECK (length(trim(source)) > 0),
    fetched_at       TEXT NOT NULL,
    PRIMARY KEY (index_name, as_of)
);
