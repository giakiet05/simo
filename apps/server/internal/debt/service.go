// Package debt keeps one running balance per person the user lends to or borrows from.
package debt

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/money"
	"simo-online/server/internal/opt"
	"simo-online/server/internal/postgres"
	"simo-online/server/internal/undo"
	"simo-online/server/internal/wallet"
)

// Directions of money between the user and a person.
const (
	Gave     = "gave"
	Received = "received"
)

// Person is someone in the debt book. A positive balance means they owe the user.
type Person struct {
	ID          uuid.UUID      `json:"id"`
	Name        string         `json:"name"`
	Balance     money.Amount   `json:"balance"`
	LastEntryOn *calendar.Date `json:"last_entry_on"`
}

// List is every person with the totals of each side.
type List struct {
	OwedToMe money.Amount `json:"owed_to_me"`
	OwedByMe money.Amount `json:"owed_by_me"`
	Items    []Person     `json:"items"`
}

// Entry is one time money changed hands. A nil wallet means it did not pass through one.
type Entry struct {
	ID         uuid.UUID     `json:"id"`
	PersonID   uuid.UUID     `json:"person_id"`
	PersonName string        `json:"person_name"`
	Direction  string        `json:"direction"`
	Amount     money.Amount  `json:"amount"`
	WalletID   *uuid.UUID    `json:"wallet_id"`
	WalletName *string       `json:"wallet_name"`
	Note       string        `json:"note"`
	OccurredOn calendar.Date `json:"occurred_on"`
	CreatedAt  time.Time     `json:"created_at"`
}

// Detail is a person with their whole history, newest first.
type Detail struct {
	Person
	Entries []Entry `json:"entries"`
}

// NewPerson is the input of CreatePerson.
type NewPerson struct {
	ID   *uuid.UUID `json:"id"`
	Name string     `json:"name"`
}

// Rename is the input of UpdatePerson.
type Rename struct {
	Name string `json:"name"`
}

// NewEntry is the input of CreateEntry.
type NewEntry struct {
	ID         *uuid.UUID     `json:"id"`
	Direction  string         `json:"direction"`
	Amount     money.Amount   `json:"amount"`
	WalletID   *uuid.UUID     `json:"wallet_id"`
	Note       string         `json:"note"`
	OccurredOn *calendar.Date `json:"occurred_on"`
}

// EntryPatch is a partial update of an entry.
type EntryPatch struct {
	Direction  opt.Field[string]        `json:"direction"`
	Amount     opt.Field[money.Amount]  `json:"amount"`
	WalletID   opt.Field[uuid.UUID]     `json:"wallet_id"`
	Note       opt.Field[string]        `json:"note"`
	OccurredOn opt.Field[calendar.Date] `json:"occurred_on"`
}

// Service implements debt use cases.
type Service struct {
	pool    postgres.Pool
	changes *undo.Manager
}

// NewService creates the debt service.
func NewService(pool postgres.Pool, changes *undo.Manager) *Service {
	return &Service{pool: pool, changes: changes}
}

const (
	personSQL = `SELECT p.id, p.name, b.balance, (SELECT max(occurred_on) FROM debt_entries WHERE person_id = p.id) AS last_entry_on
	FROM debt_people p JOIN debt_balances b ON b.person_id = p.id WHERE p.user_id = $1 AND p.archived_at IS NULL`
	entrySQL = `SELECT e.id, e.person_id, p.name AS person_name, e.direction, e.amount, e.wallet_id, w.name AS wallet_name,
	e.note, e.occurred_on, e.created_at
	FROM debt_entries e JOIN debt_people p ON p.id = e.person_id LEFT JOIN wallets w ON w.id = e.wallet_id
	WHERE e.user_id = $1 AND p.archived_at IS NULL`
)

// List returns every person, the most recent activity first.
func (s *Service) List(ctx context.Context, a actor.Actor) (List, error) {
	items, err := postgres.All[Person](ctx, s.pool, personSQL+` ORDER BY last_entry_on DESC NULLS LAST, p.created_at DESC`, a.UserID)
	list := List{Items: items}
	for _, item := range items {
		if item.Balance > 0 {
			list.OwedToMe += item.Balance
		} else {
			list.OwedByMe -= item.Balance
		}
	}
	return list, err
}

func getPerson(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Person, error) {
	item, err := postgres.One[Person](ctx, q, personSQL+` AND p.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The person")
	}
	return item, err
}

func getEntry(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Entry, error) {
	item, err := postgres.One[Entry](ctx, q, entrySQL+` AND e.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The entry")
	}
	return item, err
}

// Get returns a person with their history.
func (s *Service) Get(ctx context.Context, a actor.Actor, id uuid.UUID) (Detail, error) {
	person, err := getPerson(ctx, s.pool, a, id)
	if err != nil {
		return Detail{}, err
	}
	entries, err := postgres.All[Entry](ctx, s.pool, entrySQL+` AND e.person_id = $2 ORDER BY e.occurred_on DESC, e.created_at DESC`, a.UserID, id)
	return Detail{Person: person, Entries: entries}, err
}

// GetEntry returns one entry.
func (s *Service) GetEntry(ctx context.Context, a actor.Actor, id uuid.UUID) (Entry, error) {
	return getEntry(ctx, s.pool, a, id)
}

func checkName(name string) error {
	var check apperr.Checker
	check.Text(name, "name", true, 60)
	return check.Err()
}

// CreatePerson adds a person. Two people may share a name.
func (s *Service) CreatePerson(ctx context.Context, a actor.Actor, input NewPerson) (item Person, undoID *uuid.UUID, isNew bool, err error) {
	name := strings.TrimSpace(input.Name)
	if err := checkName(name); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	undoID, err = s.changes.Run(ctx, a, "debt_person.create", func(u *undo.Unit) error {
		existing, err := getPerson(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err, existing.Name == name)
		if err != nil || !isNew {
			return err
		}
		if err := u.Track(ctx, "debt_people", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO debt_people (id, user_id, name) VALUES ($1, $2, $3)`, id, a.UserID, name); err != nil {
			return fmt.Errorf("insert person: %w", err)
		}
		item, err = getPerson(ctx, u, a, id)
		return err
	})
	return item, undoID, isNew, err
}

// UpdatePerson renames a person.
func (s *Service) UpdatePerson(ctx context.Context, a actor.Actor, id uuid.UUID, input Rename) (item Person, undoID *uuid.UUID, err error) {
	name := strings.TrimSpace(input.Name)
	if err := checkName(name); err != nil {
		return item, nil, err
	}
	undoID, err = s.setPerson(ctx, a, id, "debt_person.update", `name = $3`, name)
	if err != nil {
		return item, nil, err
	}
	item, err = getPerson(ctx, s.pool, a, id)
	return item, undoID, err
}

// DeletePerson hides a person and their history. Wallet balances do not move,
// because the money really did change hands.
func (s *Service) DeletePerson(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.setPerson(ctx, a, id, "debt_person.delete", `archived_at = $3`, a.Now)
}

// setPerson changes one column of a visible person.
func (s *Service) setPerson(ctx context.Context, a actor.Actor, id uuid.UUID, operation, assignment string, value any) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, operation, func(u *undo.Unit) error {
		if _, err := getPerson(ctx, u, a, id); err != nil {
			return err
		}
		if err := u.Track(ctx, "debt_people", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE debt_people SET `+assignment+`, updated_at = now() WHERE user_id = $1 AND id = $2`, a.UserID, id, value); err != nil {
			return fmt.Errorf("%s: %w", operation, err)
		}
		return nil
	})
}

// checkEntry validates an entry before it is stored.
func checkEntry(item Entry) error {
	var check apperr.Checker
	check.Require(item.Direction == Gave || item.Direction == Received, "direction", "INVALID")
	check.Require(item.Amount > 0 && item.Amount <= money.Max, "amount", "OUT_OF_RANGE")
	check.Text(item.Note, "note", false, 500)
	return check.Err()
}

// CreateEntry records money given to or received from a person.
func (s *Service) CreateEntry(ctx context.Context, a actor.Actor, personID uuid.UUID, input NewEntry) (item Entry, undoID *uuid.UUID, isNew bool, err error) {
	wanted := Entry{Direction: input.Direction, Amount: input.Amount, WalletID: input.WalletID, Note: strings.TrimSpace(input.Note), OccurredOn: a.Today()}
	if input.OccurredOn != nil {
		wanted.OccurredOn = *input.OccurredOn
	}
	if err := checkEntry(wanted); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	undoID, err = s.changes.Run(ctx, a, "debt_entry.create", func(u *undo.Unit) error {
		existing, err := getEntry(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err,
			existing.PersonID == personID && existing.Direction == wanted.Direction && existing.Amount == wanted.Amount)
		if err != nil || !isNew {
			return err
		}
		if _, err := getPerson(ctx, u, a, personID); err != nil {
			return err
		}
		if wanted.WalletID != nil {
			if err := wallet.Require(ctx, u, a.UserID, *wanted.WalletID, "wallet_id"); err != nil {
				return err
			}
		}
		if err := u.Track(ctx, "debt_entries", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO debt_entries (id, user_id, person_id, direction, amount, wallet_id, note, occurred_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			id, a.UserID, personID, wanted.Direction, wanted.Amount, wanted.WalletID, wanted.Note, wanted.OccurredOn); err != nil {
			return fmt.Errorf("insert debt entry: %w", err)
		}
		item, err = getEntry(ctx, u, a, id)
		return err
	})
	return item, undoID, isNew, err
}

// UpdateEntry corrects an entry; the person's and the wallet's balances follow.
func (s *Service) UpdateEntry(ctx context.Context, a actor.Actor, id uuid.UUID, patch EntryPatch) (item Entry, undoID *uuid.UUID, err error) {
	undoID, err = s.changes.Run(ctx, a, "debt_entry.update", func(u *undo.Unit) error {
		item, err = getEntry(ctx, u, a, id)
		if err != nil {
			return err
		}
		previous := item.WalletID
		patch.Direction.Apply(&item.Direction)
		patch.Amount.Apply(&item.Amount)
		patch.Note.Apply(&item.Note)
		patch.OccurredOn.Apply(&item.OccurredOn)
		patch.WalletID.ApplyNullable(&item.WalletID)
		item.Note = strings.TrimSpace(item.Note)
		if err := checkEntry(item); err != nil {
			return err
		}
		if item.WalletID != nil && (previous == nil || *previous != *item.WalletID) {
			if err := wallet.Require(ctx, u, a.UserID, *item.WalletID, "wallet_id"); err != nil {
				return err
			}
		}
		if err := u.Track(ctx, "debt_entries", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE debt_entries SET direction = $3, amount = $4, wallet_id = $5, note = $6, occurred_on = $7, updated_at = now()
			WHERE user_id = $1 AND id = $2`, a.UserID, id, item.Direction, item.Amount, item.WalletID, item.Note, item.OccurredOn); err != nil {
			return fmt.Errorf("update debt entry: %w", err)
		}
		item, err = getEntry(ctx, u, a, id)
		return err
	})
	return item, undoID, err
}

// DeleteEntry removes one entry.
func (s *Service) DeleteEntry(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "debt_entry.delete", func(u *undo.Unit) error {
		if _, err := getEntry(ctx, u, a, id); err != nil {
			return err
		}
		if err := u.Track(ctx, "debt_entries", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `DELETE FROM debt_entries WHERE user_id = $1 AND id = $2`, a.UserID, id); err != nil {
			return fmt.Errorf("delete debt entry: %w", err)
		}
		return nil
	})
}
