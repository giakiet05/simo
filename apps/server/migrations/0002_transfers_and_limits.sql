-- Transfers become a kind of activity next to income and expenses and no longer carry
-- a fee, only categories have limits, and five quick entries can be pinned.

-- A fee is ordinary spending from the source wallet, so no balance changes.
INSERT INTO transactions (user_id, kind, amount, note, wallet_id, occurred_on, created_at)
SELECT user_id, 'expense', fee, 'Phí chuyển tiền', from_wallet_id, occurred_on, created_at
FROM wallet_transfers WHERE fee > 0;

-- Snapshots of the old columns can no longer be restored.
DELETE FROM change_sets
WHERE changes @> '[{"table": "budgets"}]' OR changes @> '[{"table": "wallet_transfers"}]';

DROP VIEW wallet_balances;
DROP VIEW wallet_movements;
DROP VIEW cash_flow_entries;
ALTER TABLE wallet_transfers DROP COLUMN fee;
DROP TABLE budgets;

ALTER TABLE quick_entries DROP CONSTRAINT quick_entries_pin_position_check;
ALTER TABLE quick_entries ADD CONSTRAINT quick_entries_pin_position_check CHECK (pin_position BETWEEN 1 AND 5);

-- Same order as the transaction index, so both sides of activity_entries merge without a sort.
DROP INDEX wallet_transfers_user_date_idx;
CREATE INDEX wallet_transfers_user_date_idx ON wallet_transfers (user_id, occurred_on DESC, created_at DESC, id DESC);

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

-- What the transaction list shows: income, expenses and transfers. A transfer has a
-- second wallet and never counts as income or spending.
CREATE VIEW activity_entries AS
SELECT user_id, id, kind, amount, formula, note, wallet_id, NULL::uuid AS to_wallet_id, category_id,
       occurred_on, recurring_rule_id, created_at
FROM transactions
UNION ALL
SELECT user_id, id, 'transfer', amount, NULL, note, from_wallet_id, to_wallet_id, NULL,
       occurred_on, NULL, created_at
FROM wallet_transfers;
