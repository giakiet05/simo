package recurring

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"simo/server/internal/calendar"
	"simo/server/internal/postgres"
	"simo/server/internal/undo"
)

const (
	batchSize = 100
	// A rule catches up at most this many missed runs per pass, so one old rule cannot
	// hold the others back after a long outage.
	maxCatchUp = 60
)

// RunWorker records due rules every interval until ctx ends.
func (s *Service) RunWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if created, err := s.RunDue(ctx); err != nil {
			slog.ErrorContext(ctx, "recurring run failed", "error", err, "created", created)
		} else if created > 0 {
			slog.InfoContext(ctx, "recurring transactions created", "count", created)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunDue records every rule whose day has come on its owner's calendar, and returns
// how many transactions were created. Running it twice creates nothing extra.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	type due struct{ UserID, RuleID uuid.UUID }
	created := 0
	var after uuid.UUID
	for {
		rows, err := postgres.All[due](ctx, s.pool, `SELECT r.user_id, r.id AS rule_id
			FROM recurring_rules r JOIN users u ON u.id = r.user_id
			WHERE r.is_active
			  AND (
			    r.next_run_on < (now() AT TIME ZONE u.timezone)::date
			    OR (r.next_run_on = (now() AT TIME ZONE u.timezone)::date AND r.run_time <= to_char(now() AT TIME ZONE u.timezone, 'HH24:MI'))
			  )
			  AND r.id > $1
			  AND EXISTS (SELECT 1 FROM wallets w WHERE w.user_id = r.user_id AND w.is_default)
			ORDER BY r.id LIMIT $2`, after, batchSize)
		if err != nil {
			return created, err
		}
		for _, row := range rows {
			count, err := s.runOne(ctx, row.UserID, row.RuleID)
			if err != nil {
				// One broken rule must not stop everyone else's.
				slog.ErrorContext(ctx, "recurring rule failed", "rule_id", row.RuleID, "error", err)
			}
			created += count
			after = row.RuleID
		}
		if len(rows) < batchSize || ctx.Err() != nil {
			return created, ctx.Err()
		}
	}
}

// runOne records the missed runs of one rule and moves its schedule forward.
func (s *Service) runOne(ctx context.Context, userID, ruleID uuid.UUID) (int, error) {
	type row struct {
		Name string
		Schedule
		NextRunOn calendar.Date
		RunTime   string
		Today     calendar.Date
		NowTime   string
	}
	created := 0
	err := postgres.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Same lock as user changes, so an edit and a run never interleave.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		rule, err := postgres.One[row](ctx, tx, `SELECT r.name, r.frequency, r.every, r.weekdays, r.month_day, r.next_run_on, r.run_time,
			(now() AT TIME ZONE u.timezone)::date AS today,
			to_char(now() AT TIME ZONE u.timezone, 'HH24:MI') AS now_time
			FROM recurring_rules r JOIN users u ON u.id = r.user_id WHERE r.id = $1 AND r.is_active`, ruleID)
		if postgres.NotFound(err) {
			return nil // switched off or deleted since the scan
		}
		if err != nil {
			return err
		}
		next := rule.NextRunOn
		for range maxCatchUp {
			if next.After(rule.Today) || (next == rule.Today && rule.RunTime > rule.NowTime) {
				break
			}
			tag, err := tx.Exec(ctx, `INSERT INTO transactions (user_id, kind, amount, note, wallet_id, category_id, occurred_on, recurring_rule_id, scheduled_for)
				SELECT r.user_id, r.kind, r.amount, $3,
				       COALESCE(r.wallet_id, (SELECT id FROM wallets WHERE user_id = r.user_id AND is_default)), r.category_id, $2, r.id, $2
				FROM recurring_rules r WHERE r.id = $1
				ON CONFLICT (recurring_rule_id, scheduled_for) DO NOTHING`, ruleID, next, Note(rule.Name))
			if err != nil {
				return fmt.Errorf("record run: %w", err)
			}
			created += int(tag.RowsAffected())
			next = rule.Next(next)
		}
		if _, err := tx.Exec(ctx, `UPDATE recurring_rules SET next_run_on = $2, updated_at = now() WHERE id = $1`, ruleID, next); err != nil {
			return fmt.Errorf("move schedule: %w", err)
		}
		return undo.CheckTotals(ctx, tx, userID)
	})
	if err != nil {
		return 0, err
	}
	if created > 0 {
		s.publisher.Publish(userID, "transactions", "recurring")
	}
	return created, nil
}
