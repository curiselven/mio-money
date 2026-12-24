-- 内部转账：一次填写同时生成转出侧和转入侧两份快照，两侧余额一减一增，
-- 净资产相抵。转出快照 transfer_cents = -amount_cents，转入快照 = +amount_cents。
-- 状态不单独落库，读取时由两份生成快照的状态推导（pending / confirmed /
-- undone / rejected / partial），避免和 snapshots 不一致；undone_at 记录
-- undo_transfer 整笔撤销的时间。金额用正整数分。

CREATE TABLE transfers (
    id               TEXT PRIMARY KEY CHECK (length(trim(id)) > 0),
    as_of            TEXT NOT NULL,
    from_account_id  TEXT NOT NULL REFERENCES accounts(id),
    to_account_id    TEXT NOT NULL REFERENCES accounts(id),
    amount_cents     INTEGER NOT NULL CHECK (amount_cents > 0),
    note             TEXT NOT NULL DEFAULT '',
    from_snapshot_id TEXT NOT NULL REFERENCES snapshots(id),
    to_snapshot_id   TEXT NOT NULL REFERENCES snapshots(id),
    created_at       TEXT NOT NULL,
    undone_at        TEXT,
    CHECK (from_account_id <> to_account_id),
    CHECK (from_snapshot_id <> to_snapshot_id)
);

CREATE INDEX transfers_by_created ON transfers(created_at DESC, id);
CREATE INDEX transfers_by_as_of ON transfers(as_of);
CREATE INDEX transfers_by_from_snapshot ON transfers(from_snapshot_id);
CREATE INDEX transfers_by_to_snapshot ON transfers(to_snapshot_id);
