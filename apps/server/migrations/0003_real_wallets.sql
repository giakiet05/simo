-- Recurring rules and quick entries point at a real wallet instead of "whatever the
-- default is". NULL is only left for users without any wallet.
UPDATE recurring_rules r SET wallet_id = w.id
FROM wallets w WHERE w.user_id = r.user_id AND w.is_default AND r.wallet_id IS NULL;

UPDATE quick_entries q SET wallet_id = w.id
FROM wallets w WHERE w.user_id = q.user_id AND w.is_default AND q.wallet_id IS NULL;
