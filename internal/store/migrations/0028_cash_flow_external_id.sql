-- 账单导入的外部交易单号，用于重复导入去重。微信/支付宝按「单号 + 方向 + 金额」
-- 判重（退款可能与原交易共用单号），没有单号的银行账单由服务层按单据字段组合判重；
-- 空字符串表示手工记录或没有单号。部分唯一索引只约束已写入的单号，手工记录和
-- 空单号不受影响。

ALTER TABLE cash_flows ADD COLUMN external_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX cash_flows_external_id_unique ON cash_flows(external_id, direction, amount_cents) WHERE external_id <> '';
