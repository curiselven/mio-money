ALTER TABLE loans ADD COLUMN day_count TEXT NOT NULL DEFAULT 'act_360'
    CHECK (day_count IN ('act_360', 'act_365'));

ALTER TABLE loan_histories ADD COLUMN day_count TEXT NOT NULL DEFAULT 'act_360'
    CHECK (day_count IN ('act_360', 'act_365'));
