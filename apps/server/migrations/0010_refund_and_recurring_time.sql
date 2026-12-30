-- Support refund transactions (reducing spending of the purchase month)
-- and customizable run_time (HH:MM) for recurring rules.

ALTER TABLE recurring_rules
    ADD COLUMN run_time TEXT NOT NULL DEFAULT '00:00'
        CHECK (run_time ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$');

ALTER TABLE transactions
    DROP CONSTRAINT transactions_kind_check,
    ADD CONSTRAINT transactions_kind_check CHECK (kind IN ('income', 'expense', 'refund')),
    DROP CONSTRAINT transactions_user_id_category_id_kind_fkey,
    ADD CONSTRAINT transactions_user_id_category_id_fkey
        FOREIGN KEY (user_id, category_id) REFERENCES categories (user_id, id) ON DELETE SET NULL (category_id),
    ADD COLUMN effective_month DATE
        CHECK (effective_month IS NULL OR EXTRACT(DAY FROM effective_month) = 1),
    ADD CONSTRAINT transactions_effective_month_kind_check
        CHECK (effective_month IS NULL OR kind = 'refund');

CREATE INDEX transactions_refund_month_idx
    ON transactions (user_id, effective_month) WHERE kind = 'refund';

CREATE OR REPLACE VIEW wallet_movements AS
SELECT user_id, wallet_id, kind AS source, id AS source_id, occurred_on, created_at, note,
       CASE kind WHEN 'expense' THEN -amount ELSE amount END AS delta
FROM transactions
UNION ALL
SELECT user_id, from_wallet_id, 'transfer_out', id, occurred_on, created_at, note, -amount FROM wallet_transfers
UNION ALL
SELECT user_id, to_wallet_id, 'transfer_in', id, occurred_on, created_at, note, amount FROM wallet_transfers
UNION ALL
SELECT user_id, wallet_id, 'adjustment', id, occurred_on, created_at, note, delta FROM wallet_adjustments
UNION ALL
SELECT user_id, wallet_id, 'debt_' || direction, id, occurred_on, created_at, note,
       CASE direction WHEN 'received' THEN amount ELSE -amount END
FROM debt_entries WHERE wallet_id IS NOT NULL;

CREATE OR REPLACE VIEW activity_entries AS
SELECT user_id, id, kind, amount, formula, note, wallet_id, NULL::uuid AS to_wallet_id, category_id,
       occurred_on, recurring_rule_id, created_at, effective_month
FROM transactions
UNION ALL
SELECT user_id, id, 'transfer', amount, NULL, note, from_wallet_id, to_wallet_id, NULL,
       occurred_on, NULL, created_at, NULL::date
FROM wallet_transfers;
