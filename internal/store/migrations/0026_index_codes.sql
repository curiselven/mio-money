-- 指数代码按指数名称全局保存，用于桌面端「指数」页在名称旁显示代码。
-- 与 plan_fund_indexes、index_quotes、index_daily 一样按名称关联、不设外键：
-- 指数改名或暂未登记代码时只影响展示，不影响行情和历史日线。
-- 未登记代码的指数（债券、原油、黄金等）不在界面显示代码，之后可用 MCP
-- set_index_code 补充。

CREATE TABLE index_codes (
    index_name TEXT PRIMARY KEY CHECK (length(trim(index_name)) > 0),
    code       TEXT NOT NULL CHECK (length(trim(code)) > 0)
);

INSERT INTO index_codes(index_name, code) VALUES
    ('沪深300', '000300'),
    ('中证500', '000905'),
    ('上证50', '000016'),
    ('中证A500', '000510'),
    ('中证主要消费', '000932'),
    ('中证红利', '000922'),
    ('中证红利低波动', 'H30269'),
    ('中证红利低波动100', '930955'),
    ('中证医疗', '399989'),
    ('中证全指医药卫生', '000991'),
    ('中证养老产业', '399812'),
    ('中证海外中国互联网50', 'H30533'),
    ('中证海外中国互联网', 'H11137'),
    ('恒生指数', 'HSI'),
    ('恒生科技', 'HSTECH'),
    ('纳斯达克100', 'NDX'),
    ('标普500', 'SPX');
