-- One record holds less than a billion. A balance or a goal is a total and may be larger,
-- and the difference between two balances needs even more room than NUMERIC(14, 2) has.
DROP VIEW wallet_balances;
DROP VIEW wallet_movements;

ALTER TABLE wallets DROP CONSTRAINT wallets_initial_balance_check;
ALTER TABLE wallets ADD CONSTRAINT wallets_initial_balance_check CHECK (abs(initial_balance) <= 999999999999);
ALTER TABLE wallet_adjustments ALTER COLUMN actual_balance TYPE NUMERIC(17, 2), ALTER COLUMN delta TYPE NUMERIC(17, 2);
ALTER TABLE goals DROP CONSTRAINT goals_target_amount_check;
ALTER TABLE goals ADD CONSTRAINT goals_target_amount_check CHECK (target_amount > 0 AND target_amount <= 999999999999);
ALTER TABLE transactions DROP CONSTRAINT transactions_amount_check;
ALTER TABLE transactions ADD CONSTRAINT transactions_amount_check CHECK (amount > 0 AND amount <= 999999999);
ALTER TABLE wallet_transfers DROP CONSTRAINT wallet_transfers_amount_check;
ALTER TABLE wallet_transfers ADD CONSTRAINT wallet_transfers_amount_check CHECK (amount > 0 AND amount <= 999999999);
ALTER TABLE debt_entries DROP CONSTRAINT debt_entries_amount_check;
ALTER TABLE debt_entries ADD CONSTRAINT debt_entries_amount_check CHECK (amount > 0 AND amount <= 999999999);
ALTER TABLE goal_entries DROP CONSTRAINT goal_entries_amount_check;
ALTER TABLE goal_entries ADD CONSTRAINT goal_entries_amount_check CHECK (amount > 0 AND amount <= 999999999);
ALTER TABLE recurring_rules DROP CONSTRAINT recurring_rules_amount_check;
ALTER TABLE recurring_rules ADD CONSTRAINT recurring_rules_amount_check CHECK (amount > 0 AND amount <= 999999999);
ALTER TABLE quick_entries DROP CONSTRAINT quick_entries_amount_check;
ALTER TABLE quick_entries ADD CONSTRAINT quick_entries_amount_check CHECK (amount > 0 AND amount <= 999999999);
ALTER TABLE category_limits DROP CONSTRAINT category_limits_amount_check;
ALTER TABLE category_limits ADD CONSTRAINT category_limits_amount_check CHECK (amount > 0 AND amount <= 999999999);

-- How text sounds, for searching: no accents or case, "ph" is "f", "k" and "q" are "c",
-- "y" is "i". "kh" stays, it is another sound. transaction.soundKey does the same in Go.
CREATE FUNCTION sound_key(value TEXT) RETURNS TEXT LANGUAGE SQL STABLE PARALLEL SAFE AS $$
    SELECT replace(translate(replace(replace(unaccent(lower(value)), 'kh', chr(1)), 'ph', 'f'), 'kqy', 'cci'), chr(1), 'kh')
$$;
CREATE EXTENSION IF NOT EXISTS fuzzystrmatch;

-- Every change of a wallet balance. All balances come from here and nowhere else.
CREATE VIEW wallet_movements AS
SELECT user_id, wallet_id, kind AS source, id AS source_id, occurred_on, created_at, note,
       CASE kind WHEN 'income' THEN amount ELSE -amount END AS delta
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

CREATE VIEW wallet_balances AS
SELECT w.user_id, w.id AS wallet_id,
       w.initial_balance + COALESCE((SELECT sum(m.delta) FROM wallet_movements m WHERE m.wallet_id = w.id), 0) AS balance
FROM wallets w;
