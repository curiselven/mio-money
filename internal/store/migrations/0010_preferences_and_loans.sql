ALTER TABLE accounts ADD COLUMN classification TEXT NOT NULL DEFAULT ''
    CHECK (classification IN ('', 'real_estate', 'credit_card'));

CREATE TABLE preferences (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    include_real_estate INTEGER NOT NULL DEFAULT 1 CHECK (include_real_estate IN (0,1)),
    confirm_large_changes INTEGER NOT NULL DEFAULT 0 CHECK (confirm_large_changes IN (0,1))
);
INSERT INTO preferences (id) VALUES (1);

CREATE TABLE loans_new (
    account_id             TEXT PRIMARY KEY REFERENCES accounts(id),
    anchor_date            TEXT NOT NULL,
    anchor_principal_cents INTEGER NOT NULL CHECK (anchor_principal_cents > 0),
    annual_rate            TEXT NOT NULL,
    method                 TEXT NOT NULL CHECK (method IN ('equal_installment','equal_principal','interest_only')),
    payment_day            INTEGER NOT NULL CHECK (payment_day BETWEEN 1 AND 31),
    remaining_periods      INTEGER NOT NULL CHECK (remaining_periods > 0),
    created_at             TEXT NOT NULL,
    updated_at             TEXT NOT NULL
);
INSERT INTO loans_new (account_id, anchor_date, anchor_principal_cents, annual_rate, method, payment_day, remaining_periods, created_at, updated_at)
SELECT account_id, anchor_date, anchor_principal_cents, annual_rate, method, payment_day, remaining_periods, created_at, updated_at FROM loans;
DROP TABLE loans;
ALTER TABLE loans_new RENAME TO loans;

CREATE TABLE loan_histories_new (
    account_id               TEXT PRIMARY KEY REFERENCES accounts(id),
    original_principal_cents INTEGER NOT NULL CHECK (original_principal_cents > 0),
    first_payment_date       TEXT NOT NULL,
    total_periods            INTEGER NOT NULL CHECK (total_periods > 0),
    method                   TEXT NOT NULL CHECK (method IN ('equal_installment','equal_principal','interest_only')),
    initial_annual_rate      TEXT NOT NULL,
    rate_changes             TEXT NOT NULL DEFAULT '[]',
    prepayments              TEXT NOT NULL DEFAULT '[]',
    created_at               TEXT NOT NULL,
    updated_at               TEXT NOT NULL,
    disbursement_date        TEXT
);
INSERT INTO loan_histories_new (account_id, original_principal_cents, first_payment_date, total_periods, method, initial_annual_rate, rate_changes, prepayments, created_at, updated_at, disbursement_date)
SELECT account_id, original_principal_cents, first_payment_date, total_periods, method, initial_annual_rate, rate_changes, prepayments, created_at, updated_at, disbursement_date FROM loan_histories;
DROP TABLE loan_histories;
ALTER TABLE loan_histories_new RENAME TO loan_histories;
