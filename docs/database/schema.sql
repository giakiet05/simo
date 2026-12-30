-- Simo database schema, PostgreSQL 18. On 17 the first migration adds uuidv7().
-- The state after every file in apps/server/migrations. Rationale and ERD: README.md in this folder.
--
-- Conventions
--   * Every foreign key between user-owned rows includes user_id, so a row can never
--     point at another user's data even if the application has a bug.
--   * Money is NUMERIC(14,2). Balances and totals are computed, never stored.
--   * occurred_on is the user's local calendar date. *_at columns are UTC instants.

CREATE EXTENSION IF NOT EXISTS unaccent;
CREATE EXTENSION IF NOT EXISTS fuzzystrmatch;

-- How text sounds, for searching: no accents or case, "ph" is "f", "k" and "q" are "c",
-- "y" is "i". "kh" stays, it is another sound. transaction.soundKey does the same in Go.
CREATE FUNCTION sound_key(value TEXT) RETURNS TEXT LANGUAGE SQL STABLE PARALLEL SAFE AS $$
    SELECT replace(translate(replace(replace(unaccent(lower(value)), 'kh', chr(1)), 'ph', 'f'), 'kqy', 'cci'), chr(1), 'kh')
$$;

-- ---------------------------------------------------------------------------
-- Identity
-- ---------------------------------------------------------------------------

CREATE TABLE users (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    google_sub   TEXT NOT NULL UNIQUE,
    email        TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    avatar_url   TEXT,
    timezone     TEXT NOT NULL DEFAULT 'Asia/Ho_Chi_Minh',
    language     TEXT NOT NULL DEFAULT 'vi'     CHECK (language IN ('vi', 'en')),
    theme              TEXT NOT NULL DEFAULT 'system' CHECK (theme IN ('light', 'dark', 'system')),
    currency           CHAR(3) NOT NULL DEFAULT 'VND',
    muted_notices      TEXT[] NOT NULL DEFAULT '{}' CHECK (muted_notices <@ ARRAY['limit', 'short', 'regular', 'week']),
    notices_checked_on DATE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   BYTEA NOT NULL UNIQUE,          -- SHA-256, the raw token is never stored
    platform     TEXT NOT NULL CHECK (platform IN ('mobile', 'web')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);

-- ---------------------------------------------------------------------------
-- Wallets and categories
-- ---------------------------------------------------------------------------

CREATE TABLE wallets (
    id                 UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id            UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name               TEXT NOT NULL CHECK (btrim(name) <> ''),
    icon               TEXT NOT NULL,
    color              TEXT NOT NULL CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
    initial_balance    NUMERIC(14, 2) NOT NULL DEFAULT 0 CHECK (abs(initial_balance) <= 999999999999),
    is_default         BOOLEAN NOT NULL DEFAULT FALSE,
    exclude_from_total BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order         INTEGER NOT NULL DEFAULT 0,
    archived_at        TIMESTAMPTZ,              -- set when the user deletes the wallet
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, id),
    CHECK (NOT (is_default AND archived_at IS NOT NULL))
);
CREATE UNIQUE INDEX wallets_one_default_idx ON wallets (user_id) WHERE is_default;

CREATE TABLE categories (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('income', 'expense')),
    name       TEXT NOT NULL CHECK (btrim(name) <> ''),
    icon       TEXT NOT NULL,
    color      TEXT NOT NULL CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, id),
    UNIQUE (user_id, id, kind)
);
CREATE UNIQUE INDEX categories_name_idx ON categories (user_id, kind, lower(btrim(name)));

-- ---------------------------------------------------------------------------
-- Category limits: one row per month in which the value changed.
-- The value of month M is the newest row with effective_month <= M.
-- amount NULL means the limit was removed from that month on.
-- ---------------------------------------------------------------------------

CREATE TABLE category_limits (
    user_id         UUID NOT NULL,
    category_id     UUID NOT NULL,
    kind            TEXT NOT NULL DEFAULT 'expense' CHECK (kind = 'expense'),
    effective_month DATE NOT NULL CHECK (EXTRACT(DAY FROM effective_month) = 1),
    amount          NUMERIC(14, 2) CHECK (amount > 0 AND amount <= 999999999),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (category_id, effective_month),
    FOREIGN KEY (user_id, category_id, kind)
        REFERENCES categories (user_id, id, kind) ON DELETE CASCADE
);
CREATE INDEX category_limits_user_idx ON category_limits (user_id, effective_month);

-- ---------------------------------------------------------------------------
-- Recurring rules
-- ---------------------------------------------------------------------------

CREATE TABLE recurring_rules (
    id          UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('income', 'expense')),
    name        TEXT NOT NULL CHECK (btrim(name) <> ''),
    amount      NUMERIC(14, 2) NOT NULL CHECK (amount > 0 AND amount <= 999999999),
    category_id UUID,
    wallet_id   UUID,                            -- NULL only while the user has no wallet
    frequency   TEXT NOT NULL CHECK (frequency IN ('day', 'week', 'month', 'year')),
    every       SMALLINT NOT NULL DEFAULT 1 CHECK (every BETWEEN 1 AND 365),
    weekdays    SMALLINT[],                      -- ISO weekdays, 1 = Monday
    month_day   SMALLINT CHECK (month_day BETWEEN 1 AND 31),
    next_run_on DATE NOT NULL,
    run_time    TEXT NOT NULL DEFAULT '00:00' CHECK (run_time ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, id),
    CHECK (weekdays IS NULL
        OR (cardinality(weekdays) BETWEEN 1 AND 7 AND weekdays <@ ARRAY[1, 2, 3, 4, 5, 6, 7]::SMALLINT[])),
    CHECK (weekdays IS NULL OR frequency IN ('day', 'week')),
    CHECK ((month_day IS NOT NULL) = (frequency IN ('month', 'year'))),
    FOREIGN KEY (user_id, category_id, kind)
        REFERENCES categories (user_id, id, kind) ON DELETE SET NULL (category_id),
    FOREIGN KEY (user_id, wallet_id) REFERENCES wallets (user_id, id)
);
CREATE INDEX recurring_rules_due_idx ON recurring_rules (next_run_on) WHERE is_active;
CREATE INDEX recurring_rules_user_idx ON recurring_rules (user_id);

-- ---------------------------------------------------------------------------
-- Money records
-- ---------------------------------------------------------------------------

CREATE TABLE transactions (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id           UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind              TEXT NOT NULL CHECK (kind IN ('income', 'expense', 'refund')),
    amount            NUMERIC(14, 2) NOT NULL CHECK (amount > 0 AND amount <= 999999999),
    formula           TEXT,                      -- calculator input, e.g. 45000+20000
    note              TEXT NOT NULL DEFAULT '',
    wallet_id         UUID NOT NULL,
    category_id       UUID,                      -- NULL: uncategorized
    occurred_on       DATE NOT NULL,
    effective_month   DATE CHECK (effective_month IS NULL OR EXTRACT(DAY FROM effective_month) = 1),
    recurring_rule_id UUID,
    scheduled_for     DATE,                      -- NULL for manual runs of a rule
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (effective_month IS NULL OR kind = 'refund'),
    FOREIGN KEY (user_id, wallet_id) REFERENCES wallets (user_id, id),
    FOREIGN KEY (user_id, category_id)
        REFERENCES categories (user_id, id) ON DELETE SET NULL (category_id),
    FOREIGN KEY (user_id, recurring_rule_id)
        REFERENCES recurring_rules (user_id, id) ON DELETE SET NULL (recurring_rule_id)
);
CREATE INDEX transactions_user_date_idx ON transactions (user_id, occurred_on DESC, created_at DESC, id DESC);
-- Covering: balances are summed from the index without reading the table.
CREATE INDEX transactions_wallet_idx ON transactions (wallet_id, occurred_on DESC) INCLUDE (kind, amount);
CREATE INDEX transactions_category_idx ON transactions (category_id, occurred_on DESC);
CREATE INDEX transactions_refund_month_idx ON transactions (user_id, effective_month) WHERE kind = 'refund';
-- A scheduled occurrence can create at most one transaction, even if the worker retries.
CREATE UNIQUE INDEX transactions_recurring_once_idx ON transactions (recurring_rule_id, scheduled_for);

CREATE TABLE wallet_transfers (
    id             UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id        UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    from_wallet_id UUID NOT NULL,
    to_wallet_id   UUID NOT NULL,
    amount         NUMERIC(14, 2) NOT NULL CHECK (amount > 0 AND amount <= 999999999),
    note           TEXT NOT NULL DEFAULT '',
    occurred_on    DATE NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (from_wallet_id <> to_wallet_id),
    FOREIGN KEY (user_id, from_wallet_id) REFERENCES wallets (user_id, id),
    FOREIGN KEY (user_id, to_wallet_id) REFERENCES wallets (user_id, id)
);
-- Same order as the transaction index, so both sides of activity_entries merge without a sort.
CREATE INDEX wallet_transfers_user_date_idx ON wallet_transfers (user_id, occurred_on DESC, created_at DESC, id DESC);
CREATE INDEX wallet_transfers_from_idx ON wallet_transfers (from_wallet_id, occurred_on DESC);
CREATE INDEX wallet_transfers_to_idx ON wallet_transfers (to_wallet_id, occurred_on DESC);

CREATE TABLE wallet_adjustments (
    id             UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id        UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    wallet_id      UUID NOT NULL,
    actual_balance NUMERIC(17, 2) NOT NULL,      -- what the user counted
    delta          NUMERIC(17, 2) NOT NULL CHECK (delta <> 0),
    note           TEXT NOT NULL DEFAULT '',
    occurred_on    DATE NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, wallet_id) REFERENCES wallets (user_id, id)
);
CREATE INDEX wallet_adjustments_wallet_idx ON wallet_adjustments (wallet_id, occurred_on DESC);
CREATE INDEX wallet_adjustments_user_idx ON wallet_adjustments (user_id);

-- ---------------------------------------------------------------------------
-- Debts
-- ---------------------------------------------------------------------------

CREATE TABLE debt_people (
    id          UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT NOT NULL CHECK (btrim(name) <> ''),   -- duplicates are allowed
    archived_at TIMESTAMPTZ,                     -- set when the user deletes the person
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, id)
);

CREATE TABLE debt_entries (
    id          UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    person_id   UUID NOT NULL,
    direction   TEXT NOT NULL CHECK (direction IN ('gave', 'received')),
    amount      NUMERIC(14, 2) NOT NULL CHECK (amount > 0 AND amount <= 999999999),
    wallet_id   UUID,                            -- NULL: not paid through a wallet
    note        TEXT NOT NULL DEFAULT '',
    occurred_on DATE NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, person_id) REFERENCES debt_people (user_id, id) ON DELETE CASCADE,
    FOREIGN KEY (user_id, wallet_id) REFERENCES wallets (user_id, id)
);
CREATE INDEX debt_entries_person_idx ON debt_entries (person_id, occurred_on DESC);
CREATE INDEX debt_entries_wallet_idx ON debt_entries (wallet_id, occurred_on DESC) WHERE wallet_id IS NOT NULL;
CREATE INDEX debt_entries_user_idx ON debt_entries (user_id);

-- ---------------------------------------------------------------------------
-- Saving goals
-- ---------------------------------------------------------------------------

CREATE TABLE goals (
    id            UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id       UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name          TEXT NOT NULL CHECK (btrim(name) <> ''),
    icon          TEXT NOT NULL,
    color         TEXT NOT NULL CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
    target_amount NUMERIC(14, 2) NOT NULL CHECK (target_amount > 0 AND target_amount <= 999999999999),
    target_date   DATE,
    note          TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, id)
);

-- Money set aside for a goal stays in its wallet, so entries never change a balance.
CREATE TABLE goal_entries (
    id          UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    goal_id     UUID NOT NULL,
    direction   TEXT NOT NULL CHECK (direction IN ('deposit', 'withdraw')),
    amount      NUMERIC(14, 2) NOT NULL CHECK (amount > 0 AND amount <= 999999999),
    note        TEXT NOT NULL DEFAULT '',
    occurred_on DATE NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, goal_id) REFERENCES goals (user_id, id) ON DELETE CASCADE
);
CREATE INDEX goal_entries_goal_idx ON goal_entries (goal_id, occurred_on DESC);
CREATE INDEX goal_entries_user_idx ON goal_entries (user_id);

-- Regular payments the user does not want suggested as recurring rules.
CREATE TABLE ignored_payments (
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL CHECK (char_length(key) BETWEEN 1 AND 200),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);

-- Things the server noticed. Clients write the sentence from kind and data.
CREATE TABLE notices (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('limit_soon', 'limit_over', 'short', 'price', 'regular', 'week')),
    data       JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at    TIMESTAMPTZ
);
CREATE INDEX notices_user_idx ON notices (user_id, id DESC);

-- What was already told. Kept longer than the notice, so nothing is repeated.
CREATE TABLE notice_keys (
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);

-- ---------------------------------------------------------------------------
-- Quick entries
-- ---------------------------------------------------------------------------

CREATE TABLE quick_entries (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT NOT NULL CHECK (btrim(name) <> ''),
    kind         TEXT NOT NULL DEFAULT 'expense' CHECK (kind = 'expense'),
    amount       NUMERIC(14, 2) NOT NULL CHECK (amount > 0 AND amount <= 999999999),
    category_id  UUID,
    wallet_id    UUID,                           -- NULL only while the user has no wallet
    pin_position SMALLINT CHECK (pin_position BETWEEN 1 AND 5),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, pin_position) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (user_id, category_id, kind)
        REFERENCES categories (user_id, id, kind) ON DELETE SET NULL (category_id),
    FOREIGN KEY (user_id, wallet_id) REFERENCES wallets (user_id, id)
);

-- ---------------------------------------------------------------------------
-- Undo
-- ---------------------------------------------------------------------------

CREATE TABLE change_sets (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source     TEXT NOT NULL CHECK (source IN ('app', 'ai')),
    operation  TEXT NOT NULL,                    -- e.g. transaction.delete
    changes    JSONB NOT NULL,                   -- [{table, id, before, after}]
    undone_at  TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, id)
);
CREATE INDEX change_sets_created_idx ON change_sets (created_at);

-- ---------------------------------------------------------------------------
-- AI module. Nothing outside the module reads or references these tables.
-- ---------------------------------------------------------------------------

-- Deleting the chat must not hand out a new daily allowance.
CREATE TABLE ai_deleted_usage (
    user_id    UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    tokens     INTEGER NOT NULL,       -- used on the day of the last deletion, before it
    deleted_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE ai_messages (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role         TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    reply_to     UUID,
    content      TEXT NOT NULL DEFAULT '',
    has_image    BOOLEAN NOT NULL DEFAULT false,
    cards        JSONB NOT NULL DEFAULT '[]',
    tool_summary JSONB NOT NULL DEFAULT '[]',    -- compact tool results kept for follow-up questions
    status       TEXT NOT NULL DEFAULT 'done' CHECK (status IN ('running', 'done', 'cancelled', 'failed')),
    tokens       INTEGER NOT NULL DEFAULT 0,     -- model usage, counted against the daily allowance
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, reply_to) REFERENCES ai_messages (user_id, id) ON DELETE CASCADE,
    CHECK ((role = 'assistant') = (reply_to IS NOT NULL))
);
CREATE INDEX ai_messages_user_idx ON ai_messages (user_id, created_at DESC);
CREATE UNIQUE INDEX ai_messages_one_reply_idx ON ai_messages (reply_to);

CREATE TABLE ai_actions (
    id            UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id       UUID NOT NULL,
    message_id    UUID NOT NULL,
    tool          TEXT NOT NULL,
    arguments     JSONB NOT NULL,
    status        TEXT NOT NULL CHECK (status IN ('pending', 'done', 'cancelled', 'failed', 'undone')),
    change_set_id UUID,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, message_id) REFERENCES ai_messages (user_id, id) ON DELETE CASCADE,
    FOREIGN KEY (user_id, change_set_id)
        REFERENCES change_sets (user_id, id) ON DELETE SET NULL (change_set_id)
);
CREATE INDEX ai_actions_message_idx ON ai_actions (message_id);

-- Things the user asked the assistant to remember in every chat.
CREATE TABLE ai_memories (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    content    TEXT NOT NULL CHECK (char_length(content) BETWEEN 1 AND 200),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ai_memories_user_idx ON ai_memories (user_id, updated_at DESC);

-- ---------------------------------------------------------------------------
-- Views: the single definition of balances and of the transaction list
-- ---------------------------------------------------------------------------

-- Every change to a wallet balance, one row per effect.
CREATE VIEW wallet_movements AS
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

CREATE VIEW wallet_balances AS
SELECT w.user_id, w.id AS wallet_id,
       w.initial_balance + COALESCE((SELECT sum(m.delta) FROM wallet_movements m WHERE m.wallet_id = w.id), 0) AS balance
FROM wallets w;

-- What the transaction list shows: income, expenses, refunds and transfers. A transfer has a
-- second wallet and never counts as income or spending.
CREATE VIEW activity_entries AS
SELECT user_id, id, kind, amount, formula, note, wallet_id, NULL::uuid AS to_wallet_id, category_id,
       occurred_on, recurring_rule_id, created_at, effective_month
FROM transactions
UNION ALL
SELECT user_id, id, 'transfer', amount, NULL, note, from_wallet_id, to_wallet_id, NULL,
       occurred_on, NULL, created_at, NULL::date
FROM wallet_transfers;

-- Positive: the person owes the user. Negative: the user owes the person.
CREATE VIEW debt_balances AS
SELECT p.user_id, p.id AS person_id,
       COALESCE(sum(CASE e.direction WHEN 'gave' THEN e.amount ELSE -e.amount END), 0) AS balance
FROM debt_people p LEFT JOIN debt_entries e ON e.person_id = p.id
GROUP BY p.user_id, p.id;

CREATE VIEW goal_progress AS
SELECT g.user_id, g.id AS goal_id, g.target_amount,
       COALESCE(sum(CASE e.direction WHEN 'deposit' THEN e.amount ELSE -e.amount END), 0) AS saved
FROM goals g LEFT JOIN goal_entries e ON e.goal_id = g.id
GROUP BY g.user_id, g.id, g.target_amount;
