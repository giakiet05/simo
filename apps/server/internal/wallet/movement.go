package wallet

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/money"
	"simo-online/server/internal/page"
	"simo-online/server/internal/postgres"
)

// Movement is one effect on a wallet's balance. Title names the other side:
// a category, wallet or person.
type Movement struct {
	Source        string        `json:"source"`
	SourceID      uuid.UUID     `json:"source_id"`
	OccurredOn    calendar.Date `json:"occurred_on"`
	CreatedAt     time.Time     `json:"created_at"`
	Note          string        `json:"note"`
	Delta         money.Amount  `json:"delta"`
	Title         *string       `json:"title"`
	CategoryIcon  *string       `json:"category_icon"`
	CategoryColor *string       `json:"category_color"`
}

var sources = []string{
	"income", "expense", "transfer_out", "transfer_in", "adjustment", "debt_gave", "debt_received",
}

// position is the sort key of the last row on a page.
type position struct {
	On     calendar.Date `json:"on"`
	At     time.Time     `json:"at"`
	ID     uuid.UUID     `json:"id"`
	Source string        `json:"source"`
}

const movementSQL = `
SELECT m.source, m.source_id, m.occurred_on, m.created_at, m.note, m.delta,
       COALESCE(c.name, ow.name, p.name) AS title, c.icon AS category_icon, c.color AS category_color
FROM (
    SELECT * FROM wallet_movements
    WHERE user_id = $1 AND wallet_id = $2
      AND ($3::date IS NULL OR occurred_on BETWEEN $3 AND $4)
      AND (cardinality($5::text[]) = 0 OR source = ANY($5))
      AND ($6::date IS NULL OR (occurred_on, created_at, source_id, source) < ($6, $7::timestamptz, $8::uuid, $9::text))
    ORDER BY occurred_on DESC, created_at DESC, source_id DESC, source DESC
    LIMIT $10
) m
LEFT JOIN transactions t ON m.source IN ('income', 'expense') AND t.id = m.source_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN wallet_transfers f ON m.source LIKE 'transfer%' AND f.id = m.source_id
LEFT JOIN wallets ow ON ow.id = CASE m.source WHEN 'transfer_in' THEN f.from_wallet_id ELSE f.to_wallet_id END
LEFT JOIN debt_entries d ON m.source LIKE 'debt%' AND d.id = m.source_id
LEFT JOIN debt_people p ON p.id = d.person_id
ORDER BY m.occurred_on DESC, m.created_at DESC, m.source_id DESC, m.source DESC`

// Movements lists the history of a wallet, newest first.
//
// month limits the period when not nil and only filters by source when not empty.
// It returns the cursor of the next page, or "" at the end.
func (s *Service) Movements(ctx context.Context, a actor.Actor, id uuid.UUID, month *calendar.Month, only []string, request page.Request) ([]Movement, string, error) {
	for _, source := range only {
		if !slices.Contains(sources, source) {
			return nil, "", apperr.New(apperr.Malformed, "Unknown source.")
		}
	}
	if _, err := get(ctx, s.pool, a, id); err != nil {
		return nil, "", err
	}
	var from, to, on, at, after, source any
	if month != nil {
		from, to = month.First(), month.Last()
	}
	if request.Cursor != "" {
		var last position
		if err := page.Decode(request.Cursor, &last); err != nil {
			return nil, "", err
		}
		on, at, after, source = last.On, last.At, last.ID, last.Source
	}
	if only == nil {
		only = []string{}
	}
	items, err := postgres.All[Movement](ctx, s.pool, movementSQL,
		a.UserID, id, from, to, only, on, at, after, source, request.Limit+1)
	if err != nil || len(items) <= request.Limit {
		return items, "", err
	}
	items = items[:request.Limit]
	last := items[len(items)-1]
	next, err := page.Encode(position{last.OccurredOn, last.CreatedAt, last.SourceID, last.Source})
	return items, next, err
}
