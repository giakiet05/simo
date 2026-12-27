// Package notice decides what proactive notices to store for each user, serves them over
// HTTP, and marks them as read. It never calls AI.
package notice

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/analytics"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/events"
	"simo/server/internal/postgres"
)

const (
	// KindLimitSoon warns that a category is projected to exceed its limit this month.
	KindLimitSoon = "limit_soon"
	// KindLimitOver reports that a category has already exceeded its limit this month.
	KindLimitOver = "limit_over"
	// KindShort warns that a wallet will not cover an upcoming recurring expense.
	KindShort = "short"
	// KindPrice reports that a detected regular payment changed price.
	KindPrice = "price"
	// KindRegular reports one or more newly detected regular payments.
	KindRegular = "regular"
	// KindWeek summarizes everyday spending from the previous Monday-to-Sunday week.
	KindWeek = "week"

	// GroupLimit mutes limit_soon and limit_over notices.
	GroupLimit = "limit"
	// GroupShort mutes short notices.
	GroupShort = "short"
	// GroupRegular mutes price and regular notices.
	GroupRegular = "regular"
	// GroupWeek mutes weekly summary notices.
	GroupWeek = "week"

	listLimit       = 100
	retentionDays   = 60
	shortfallDays   = 7
	maxDailyNotices = 3
)

// Analyzer provides the read-only financial calculations used to build notices.
type Analyzer interface {
	ForecastLimits(ctx context.Context, a actor.Actor) ([]analytics.LimitForecast, error)
	Shortfalls(ctx context.Context, a actor.Actor, days int) ([]analytics.Shortfall, error)
	SummarizeWeek(ctx context.Context, a actor.Actor, monday calendar.Date) (analytics.Week, error)
	RegularPayments(ctx context.Context, a actor.Actor) (analytics.RegularPayments, error)
}

// Notice is one proactive notice returned to clients. Clients render localized text from
// Kind and Data.
type Notice struct {
	ID        uuid.UUID       `json:"id"`
	Kind      string          `json:"kind"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"created_at"`
	Read      bool            `json:"read"`
}

// List is the response of GET /notices.
type List struct {
	Items  []Notice `json:"items"`
	Unread int      `json:"unread"`
}

// Service manages proactive notices.
type Service struct {
	pool      postgres.Pool
	analyzer  Analyzer
	publisher events.Publisher
	now       func() time.Time
}

// NewService creates the notice service.
func NewService(pool postgres.Pool, analyzer Analyzer, publisher events.Publisher) *Service {
	return &Service{
		pool:      pool,
		analyzer:  analyzer,
		publisher: publisher,
		now:       time.Now,
	}
}

// SetClock overrides the clock used by RunDue and Prune. Intended for tests.
func (s *Service) SetClock(fn func() time.Time) {
	if fn == nil {
		s.now = time.Now
		return
	}
	s.now = fn
}

// List returns up to 100 notices for the acting user, newest first, along with the total
// count of unread notices.
func (s *Service) List(ctx context.Context, a actor.Actor) (List, error) {
	items, err := postgres.All[Notice](ctx, s.pool, `
		SELECT id, kind, data, created_at, (read_at IS NOT NULL) AS read
		FROM notices
		WHERE user_id = $1
		ORDER BY id DESC
		LIMIT $2`, a.UserID, listLimit)
	if err != nil {
		return List{}, err
	}
	unread, err := postgres.Scalar[int](ctx, s.pool, `
		SELECT count(*)::int FROM notices WHERE user_id = $1 AND read_at IS NULL`, a.UserID)
	if err != nil {
		return List{}, err
	}
	if items == nil {
		items = []Notice{}
	}
	return List{Items: items, Unread: unread}, nil
}

// MarkRead marks all notices of the acting user up to and including through as read.
// A through id belonging to another user or not found marks nothing.
func (s *Service) MarkRead(ctx context.Context, a actor.Actor, through uuid.UUID) error {
	if through == uuid.Nil {
		return apperr.Invalid("through", "INVALID")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE notices
		SET read_at = now()
		WHERE user_id = $1 AND id <= $2 AND read_at IS NULL
		  AND EXISTS (SELECT 1 FROM notices WHERE id = $2 AND user_id = $1)`,
		a.UserID, through)
	if err != nil {
		return fmt.Errorf("mark notices read: %w", err)
	}
	if tag.RowsAffected() > 0 {
		s.publisher.Publish(a.UserID, "notices")
	}
	return nil
}

// Prune deletes notices older than 60 days and temporary dedup keys (limit, short, week)
// older than 60 days. Keys for regular and price notices are kept so old detections are
// never repeated.
func (s *Service) Prune(ctx context.Context) error {
	cutoff := s.now().AddDate(0, 0, -retentionDays)
	if _, err := s.pool.Exec(ctx, `DELETE FROM notices WHERE created_at < $1`, cutoff); err != nil {
		return fmt.Errorf("prune notices: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `
		DELETE FROM notice_keys
		WHERE created_at < $1
		  AND (key LIKE 'limit\_%' OR key LIKE 'short:%' OR key LIKE 'week:%')`, cutoff); err != nil {
		return fmt.Errorf("prune notice keys: %w", err)
	}
	return nil
}
