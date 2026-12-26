-- One account with the odd cases of real data. $-free so it runs as one script.
INSERT INTO users (id, email, google_id, display_name, created_at) VALUES
    ('00000000-0000-0000-0000-000000000001', 'old@example.test', 'google-1', 'Old User', '2026-01-10T00:00:00Z'),
    ('00000000-0000-0000-0000-000000000002', 'nogoogle@example.test', NULL, NULL, '2026-01-10T00:00:00Z');
INSERT INTO user_settings (user_id, language, monthly_budget) VALUES ('00000000-0000-0000-0000-000000000001', 'en', 999);

INSERT INTO wallets (id, user_id, name, type, initial_balance, color, icon, is_default, priority, client_created_at, client_updated_at, deleted_at) VALUES
    ('10000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', 'Tiền mặt', 'cash', 1000, '#FF4CAF50', 'attach_money', FALSE, 1, now(), now(), NULL),
    ('10000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', 'Ngân hàng', 'bank', 5000, 'blue', 'account_balance', TRUE, 2, now(), now(), NULL),
    ('10000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000001', 'Ví cũ', 'cash', 700, '#000000', 'x', TRUE, 3, now(), now(), now());

INSERT INTO categories (id, user_id, name, type, icon, color, budget_limit, client_created_at, client_updated_at) VALUES
    ('food', '00000000-0000-0000-0000-000000000001', 'Ăn uống', 'expense', 'restaurant', '#FFE0531A', 300, '2026-01-01', now()),
    ('food2', '00000000-0000-0000-0000-000000000001', ' ăn uống ', 'expense', 'cake', NULL, NULL, '2026-01-02', now()),
    ('salary', '00000000-0000-0000-0000-000000000001', 'Lương', 'income', NULL, NULL, NULL, '2026-01-03', now()),
    ('sys_loan_lend', '00000000-0000-0000-0000-000000000001', 'Cho vay', 'expense', NULL, NULL, NULL, '2026-01-03', now());

INSERT INTO monthly_budgets (id, user_id, year, month, amount, client_created_at, client_updated_at) VALUES
    (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', 2026, 1, 2000, now(), now()),
    (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', 2026, 2, 2000, now(), now()),
    (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', 2026, 3, 0, now(), now()),
    (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', 2026, 5, 2500, now(), now());

INSERT INTO recurring_configs (id, user_id, category_id, wallet_id, name, amount, type, frequency, interval, day_of_week, days_of_week, day_of_month, next_run, client_created_at, client_updated_at) VALUES
    ('20000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', 'food', '10000000-0000-0000-0000-000000000001', 'Cơm', 30, 'expense', 'weekly', 1, 0, NULL, NULL, '2027-01-02T18:00:00Z', '2026-01-01', now()),
    ('20000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', NULL, '10000000-0000-0000-0000-000000000003', 'Nhà', 100, 'expense', 'monthly', 0, NULL, NULL, 31, '2027-01-31T00:00:00Z', '2026-01-02', now()),
    ('20000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000001', NULL, NULL, 'Xe', 10, 'expense', 'daily', 1, NULL, '5,1,1', NULL, '2027-01-01T00:00:00Z', '2026-01-03', now());

INSERT INTO transactions (id, user_id, wallet_id, category_id, recurring_config_id, amount, formula, note, type, transaction_date, client_created_at, client_updated_at, deleted_at) VALUES
    ('30000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001', 'food', '20000000-0000-0000-0000-000000000001', 65, '45+20', 'Cơm', 'expense', '2026-02-01', now(), now(), NULL),
    ('30000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000002', 'salary', NULL, 9000, NULL, NULL, 'income', '2026-02-02', now(), now(), NULL),
    ('30000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000001', NULL, 'food2', NULL, 12, NULL, 'mất ví', 'expense', '2026-02-03', now(), now(), NULL),
    ('30000000-0000-0000-0000-000000000004', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001', 'food', NULL, 500, NULL, 'đã xóa', 'expense', '2026-02-03', now(), now(), now()),
    ('30000000-0000-0000-0000-000000000005', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000002', 'salary', NULL, -40, NULL, 'âm', 'income', '2026-02-04', now(), now(), NULL),
    -- Two equal loans on the same day: the name in the note tells them apart.
    ('30000000-0000-0000-0000-000000000011', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001', 'sys_loan_lend', NULL, 200, NULL, 'Cho Nam mượn', 'expense', '2026-03-01', now(), now(), NULL),
    ('30000000-0000-0000-0000-000000000012', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000002', 'sys_loan_lend', NULL, 200, NULL, 'Cho Bình mượn', 'expense', '2026-03-01', now(), now(), NULL),
    -- Its debt was deleted in the old app.
    ('30000000-0000-0000-0000-000000000013', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000002', 'sys_loan_borrow', NULL, 77, NULL, 'Vay từ Ai Đó', 'income', '2026-03-05', now(), now(), NULL);

INSERT INTO wallet_transfers (id, user_id, source_wallet_id, destination_wallet_id, amount, fee, transfer_date, client_created_at, client_updated_at) VALUES
    ('40000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000001', 300, 5, '2026-02-10T18:30:00Z', now(), now()),
    ('40000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000003', '10000000-0000-0000-0000-000000000001', 50, 0, '2026-02-11T00:00:00Z', now(), now());

INSERT INTO loan_contacts (id, user_id, contact_name, type, total_amount, remaining_amount, client_created_at, client_updated_at) VALUES
    ('50000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', 'Nam', 'lent', 200, 200, '2026-03-01T00:00:00Z', now()),
    ('50000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', 'nam ', 'borrowed', 80, 80, '2026-03-02T00:00:00Z', now()),
    ('50000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000001', 'Bình', 'lent', 200, 150, '2026-03-03T00:00:00Z', now());
INSERT INTO loan_transactions (id, user_id, loan_id, amount, type, date, client_created_at, client_updated_at) VALUES
    ('60000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000001', '50000000-0000-0000-0000-000000000003', 200, 'lent', '2026-03-01T01:00:00Z', now(), now()),
    ('60000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', '50000000-0000-0000-0000-000000000001', 200, 'lend', '2026-03-01T02:00:00Z', now(), now());

INSERT INTO saving_goals (id, user_id, name, target_amount, current_amount, target_date, client_created_at, client_updated_at) VALUES
    ('70000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', 'Du lịch', 1000, 450, '2026-12-31', '2026-01-15T00:00:00Z', now());
INSERT INTO saving_goal_logs (id, user_id, goal_id, amount, type, log_date, client_created_at, client_updated_at) VALUES
    (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', '70000000-0000-0000-0000-000000000001', 500, 'deposit', '2026-01-20T00:00:00Z', now(), now()),
    (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', '70000000-0000-0000-0000-000000000001', 100, 'withdraw', '2026-01-21T00:00:00Z', now(), now());
