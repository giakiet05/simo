package notice

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"simo/server/internal/actor"
	"simo/server/internal/calendar"
	"simo/server/internal/postgres"
)

const (
	batchSize     = 100
	activeDays    = 14
	checkFromHour = 7
)

// RunWorker checks due accounts every interval until ctx ends.
func (s *Service) RunWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if created, err := s.RunDue(ctx); err != nil {
			slog.ErrorContext(ctx, "notice run failed", "error", err, "created", created)
		} else if created > 0 {
			slog.InfoContext(ctx, "notices created", "count", created)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunDue checks every active account whose local clock is at or past 07:00 and that has
// not been checked yet today, returning how many notices were created.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	type dueUser struct {
		ID           uuid.UUID
		Timezone     string
		Language     string
		Currency     string
		MutedNotices []string
	}
	now := s.now()
	activeSince := now.AddDate(0, 0, -activeDays)
	created := 0
	var after uuid.UUID
	for {
		rows, err := postgres.All[dueUser](ctx, s.pool, `
			SELECT u.id, u.timezone, u.language, u.currency, u.muted_notices
			FROM users u
			WHERE u.id > $1
			  AND EXTRACT(HOUR FROM ($2::timestamptz AT TIME ZONE u.timezone)) >= $3
			  AND (u.notices_checked_on IS NULL OR u.notices_checked_on <> ($2::timestamptz AT TIME ZONE u.timezone)::date)
			  AND EXISTS (
			      SELECT 1 FROM sessions s
			      WHERE s.user_id = u.id AND s.last_used_at >= $4
			  )
			ORDER BY u.id LIMIT $5`, after, now, checkFromHour, activeSince, batchSize)
		if err != nil {
			return created, err
		}
		for _, row := range rows {
			a := actor.For(ctx, row.ID, row.Timezone, row.Language, row.Currency, now)
			count, err := s.checkUser(ctx, a, row.MutedNotices, now)
			if err != nil {
				// One failing account must not stop others; do not log transaction details.
				slog.ErrorContext(ctx, "notice check failed", "user_id", row.ID, "error", err)
			}
			created += count
			after = row.ID
		}
		if len(rows) < batchSize || ctx.Err() != nil {
			return created, ctx.Err()
		}
	}
}

// checkUser computes findings, selects notices, and persists them atomically for one user.
func (s *Service) checkUser(ctx context.Context, a actor.Actor, muted []string, now time.Time) (int, error) {
	today := a.Today()
	isMuted := func(group string) bool { return slices.Contains(muted, group) }

	var findings Findings
	if !isMuted(GroupShort) {
		items, err := s.analyzer.Shortfalls(ctx, a, shortfallDays)
		if err != nil {
			return 0, fmt.Errorf("shortfalls: %w", err)
		}
		findings.Shortfalls = items
	}
	if !isMuted(GroupLimit) {
		items, err := s.analyzer.ForecastLimits(ctx, a)
		if err != nil {
			return 0, fmt.Errorf("forecast limits: %w", err)
		}
		findings.Limits = items
	}
	if !isMuted(GroupRegular) {
		reg, err := s.analyzer.RegularPayments(ctx, a)
		if err != nil {
			return 0, fmt.Errorf("regular payments: %w", err)
		}
		findings.Regular = reg.Found
	}
	if !isMuted(GroupWeek) {
		if monday := summaryMonday(today); monday != nil {
			week, err := s.analyzer.SummarizeWeek(ctx, a, *monday)
			if err != nil {
				return 0, fmt.Errorf("summarize week: %w", err)
			}
			findings.Week = &week
		}
	}

	type keyRow struct{ Key string }
	existingKeys, err := postgres.All[keyRow](ctx, s.pool, `SELECT key FROM notice_keys WHERE user_id = $1`, a.UserID)
	if err != nil {
		return 0, fmt.Errorf("load notice keys: %w", err)
	}
	told := make(map[string]bool, len(existingKeys))
	for _, row := range existingKeys {
		told[row.Key] = true
	}

	drafts := choose(today, findings, muted, told)

	created := 0
	err = postgres.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		type userState struct {
			CheckedOn *calendar.Date
		}
		state, err := postgres.One[userState](ctx, tx,
			`SELECT notices_checked_on AS checked_on FROM users WHERE id = $1 FOR NO KEY UPDATE`, a.UserID)
		if postgres.NotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		if state.CheckedOn != nil && *state.CheckedOn == today {
			return nil // already checked by another worker
		}

		for _, item := range drafts {
			insertedKeys := 0
			for _, key := range item.Keys {
				tag, err := tx.Exec(ctx,
					`INSERT INTO notice_keys (user_id, key, created_at) VALUES ($1, $2, $3) ON CONFLICT (user_id, key) DO NOTHING`,
					a.UserID, key, now)
				if err != nil {
					return fmt.Errorf("insert notice key: %w", err)
				}
				insertedKeys += int(tag.RowsAffected())
			}
			if insertedKeys == 0 {
				continue
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO notices (user_id, kind, data, created_at) VALUES ($1, $2, $3, $4)`,
				a.UserID, item.Kind, item.Data, now); err != nil {
				return fmt.Errorf("insert notice: %w", err)
			}
			created++
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET notices_checked_on = $2 WHERE id = $1`, a.UserID, today); err != nil {
			return fmt.Errorf("update notices_checked_on: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if created > 0 {
		s.publisher.Publish(a.UserID, "notices")
	}
	return created, nil
}
