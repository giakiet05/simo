// Package account signs users in, keeps their sessions and stores their settings.
package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/events"
	"simo/server/internal/opt"
	"simo/server/internal/postgres"
)

const (
	sessionLifetime = 90 * 24 * time.Hour
	// Sessions are extended at most this often, so reads rarely cause a write.
	sessionRefresh = 12 * time.Hour
)

var (
	currencyPattern   = regexp.MustCompile(`^[A-Z]{3}$`)
	validNoticeGroups = []string{"limit", "short", "regular", "week"}
)

// Seeder gives a new account its starting data.
type Seeder interface {
	Seed(ctx context.Context, q postgres.Querier, userID uuid.UUID) error
}

// User is the profile and settings of an account.
type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	AvatarURL    *string   `json:"avatar_url"`
	Timezone     string    `json:"timezone"`
	Language     string    `json:"language"`
	Theme        string    `json:"theme"`
	Currency     string    `json:"currency"`
	MutedNotices []string  `json:"muted_notices"`
}

const userColumns = `id, email, display_name, avatar_url, timezone, language, theme, currency, muted_notices`

// Onboarding says which first steps are done.
type Onboarding struct {
	HasWallet      bool `json:"has_wallet"`
	HasTransaction bool `json:"has_transaction"`
}

// Profile is the response of GET /me.
type Profile struct {
	User
	// UTCOffsetMinutes is the current offset of Timezone, for clients without a time zone database.
	UTCOffsetMinutes int        `json:"utc_offset_minutes"`
	Onboarding       Onboarding `json:"onboarding"`
	// CanWipe is true only outside production. Clients hide the option otherwise.
	CanWipe bool `json:"can_wipe"`
}

// profile completes a user with the steps done and the offset that applies now.
func (s *Service) profile(user User, steps Onboarding) (Profile, error) {
	location, err := time.LoadLocation(user.Timezone)
	if err != nil {
		return Profile{}, fmt.Errorf("load time zone of user: %w", err)
	}
	_, seconds := time.Now().In(location).Zone()
	return Profile{User: user, UTCOffsetMinutes: seconds / 60, Onboarding: steps, CanWipe: s.canWipe}, nil
}

// Session is a new sign-in. Token is shown once and stored only as a hash.
type Session struct {
	Token     string
	ExpiresAt time.Time
	User      User
	IsNew     bool
}

// Settings is a partial update of the user's preferences.
type Settings struct {
	Language     opt.Field[string]   `json:"language"`
	Theme        opt.Field[string]   `json:"theme"`
	Currency     opt.Field[string]   `json:"currency"`
	Timezone     opt.Field[string]   `json:"timezone"`
	MutedNotices opt.Field[[]string] `json:"muted_notices"`
}

// Service implements account use cases.
type Service struct {
	pool      postgres.Pool
	verifier  Verifier
	seeder    Seeder
	publisher events.Publisher
	allowed   []string
	canWipe   bool
	now       func() time.Time
}

// NewService creates the account service. Only allowedEmails may sign in, or everybody when
// the list is empty. canWipe allows Wipe and must be false in production.
func NewService(pool postgres.Pool, verifier Verifier, seeder Seeder, publisher events.Publisher, allowedEmails []string, canWipe bool) *Service {
	return &Service{
		pool: pool, verifier: verifier, seeder: seeder, publisher: publisher,
		allowed: allowedEmails, canWipe: canWipe, now: time.Now,
	}
}

// invited reports whether the owner of an email may use the app.
func (s *Service) invited(email string) bool {
	return len(s.allowed) == 0 ||
		slices.ContainsFunc(s.allowed, func(allowed string) bool { return strings.EqualFold(allowed, email) })
}

// SignIn verifies an identity token and opens a session, creating the account on first use.
func (s *Service) SignIn(ctx context.Context, idToken, platform string) (Session, error) {
	if platform != "mobile" && platform != "web" {
		return Session{}, apperr.Invalid("platform", "UNSUPPORTED")
	}
	identity, err := s.verifier.Verify(ctx, idToken)
	if err != nil {
		if errors.Is(err, errBadToken) {
			return Session{}, apperr.New(apperr.Unauthenticated, "The sign-in was rejected.")
		}
		return Session{}, err
	}
	if !s.invited(identity.Email) {
		slog.WarnContext(ctx, "sign-in refused, the email is not on the list", "platform", platform)
		return Session{}, apperr.New(apperr.NotInvited, "This account may not use the app.")
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return Session{}, fmt.Errorf("generate session token: %w", err)
	}
	session := Session{Token: base64.RawURLEncoding.EncodeToString(secret), ExpiresAt: s.now().Add(sessionLifetime)}
	err = postgres.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		user, isNew, err := s.upsert(ctx, tx, identity)
		if err != nil {
			return err
		}
		session.User, session.IsNew = user, isNew
		hash := sha256.Sum256([]byte(session.Token))
		if _, err := tx.Exec(ctx, `INSERT INTO sessions (user_id, token_hash, platform, expires_at) VALUES ($1, $2, $3, $4)`,
			user.ID, hash[:], platform, session.ExpiresAt); err != nil {
			return fmt.Errorf("store session: %w", err)
		}
		return nil
	})
	return session, err
}

// upsert finds or creates the user behind an identity and refreshes the profile.
func (s *Service) upsert(ctx context.Context, tx pgx.Tx, identity Identity) (User, bool, error) {
	id, err := postgres.Scalar[uuid.UUID](ctx, tx,
		`INSERT INTO users (google_sub, email, display_name, avatar_url) VALUES ($1, $2, $3, NULLIF($4, ''))
		 ON CONFLICT (google_sub) DO NOTHING RETURNING id`,
		identity.Subject, identity.Email, identity.Name, identity.AvatarURL)
	isNew := err == nil
	if err != nil && !postgres.NotFound(err) {
		return User{}, false, fmt.Errorf("create user: %w", err)
	}
	if isNew {
		if err := s.seeder.Seed(ctx, tx, id); err != nil {
			return User{}, false, err
		}
	}
	user, err := postgres.One[User](ctx, tx,
		`UPDATE users SET email = $2, display_name = $3, avatar_url = NULLIF($4, ''), updated_at = now()
		 WHERE google_sub = $1 RETURNING `+userColumns,
		identity.Subject, identity.Email, identity.Name, identity.AvatarURL)
	return user, isNew, err
}

// Authenticate turns a session token into the acting user and extends the session.
func (s *Service) Authenticate(ctx context.Context, token string) (actor.Actor, error) {
	rejected := apperr.New(apperr.Unauthenticated, "Please sign in.")
	if token == "" {
		return actor.Actor{}, rejected
	}
	hash := sha256.Sum256([]byte(token))
	type row struct {
		UserID     uuid.UUID
		Email      string
		Timezone   string
		Language   string
		Currency   string
		LastUsedAt time.Time
	}
	now := s.now()
	found, err := postgres.One[row](ctx, s.pool,
		`SELECT s.user_id, u.email, u.timezone, u.language, u.currency, s.last_used_at
		 FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1 AND s.expires_at > $2`, hash[:], now)
	if postgres.NotFound(err) {
		return actor.Actor{}, rejected
	}
	if err != nil {
		return actor.Actor{}, err
	}
	// Sessions opened before the list was set must stop working too.
	if !s.invited(found.Email) {
		return actor.Actor{}, rejected
	}
	if now.Sub(found.LastUsedAt) > sessionRefresh {
		if _, err := s.pool.Exec(ctx, `UPDATE sessions SET last_used_at = $2, expires_at = $3 WHERE token_hash = $1`,
			hash[:], now, now.Add(sessionLifetime)); err != nil {
			return actor.Actor{}, fmt.Errorf("extend session: %w", err)
		}
	}
	return actor.For(ctx, found.UserID, found.Timezone, found.Language, found.Currency, now), nil
}

// SignOut ends the session behind a token.
func (s *Service) SignOut(ctx context.Context, token string) error {
	hash := sha256.Sum256([]byte(token))
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash[:]); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// PruneSessions deletes expired sessions.
func (s *Service) PruneSessions(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`); err != nil {
		return fmt.Errorf("prune sessions: %w", err)
	}
	return nil
}

// Profile returns the user's settings and first-run progress.
func (s *Service) Profile(ctx context.Context, a actor.Actor) (Profile, error) {
	user, err := postgres.One[User](ctx, s.pool, `SELECT `+userColumns+` FROM users WHERE id = $1`, a.UserID)
	if err != nil {
		return Profile{}, err
	}
	steps, err := postgres.One[Onboarding](ctx, s.pool, `SELECT
		EXISTS (SELECT 1 FROM wallets WHERE user_id = $1) AS has_wallet,
		EXISTS (SELECT 1 FROM transactions WHERE user_id = $1) AS has_transaction`, a.UserID)
	if err != nil {
		return Profile{}, err
	}
	return s.profile(user, steps)
}

// UpdateSettings changes the given preferences. Changing the currency relabels
// amounts and never converts them.
func (s *Service) UpdateSettings(ctx context.Context, a actor.Actor, input Settings) (Profile, error) {
	user, err := postgres.One[User](ctx, s.pool, `SELECT `+userColumns+` FROM users WHERE id = $1`, a.UserID)
	if err != nil {
		return Profile{}, err
	}
	var check apperr.Checker
	for _, field := range []struct {
		name   string
		value  opt.Field[string]
		target *string
		valid  func(string) bool
	}{
		{"language", input.Language, &user.Language, func(v string) bool { return slices.Contains([]string{"vi", "en"}, v) }},
		{"theme", input.Theme, &user.Theme, func(v string) bool { return slices.Contains([]string{"light", "dark", "system"}, v) }},
		{"currency", input.Currency, &user.Currency, currencyPattern.MatchString},
		{"timezone", input.Timezone, &user.Timezone, validTimezone},
	} {
		if !field.value.Set {
			continue
		}
		field.value.Apply(field.target)
		check.Require(!field.value.IsNull() && field.valid(*field.target), field.name, "UNSUPPORTED")
	}
	if input.MutedNotices.Set {
		if input.MutedNotices.IsNull() {
			check.Require(false, "muted_notices", "UNSUPPORTED")
		} else {
			cleaned := make([]string, 0, len(*input.MutedNotices.Value))
			ok := true
			for _, group := range *input.MutedNotices.Value {
				if !slices.Contains(validNoticeGroups, group) {
					ok = false
					break
				}
				if !slices.Contains(cleaned, group) {
					cleaned = append(cleaned, group)
				}
			}
			check.Require(ok, "muted_notices", "UNSUPPORTED")
			user.MutedNotices = cleaned
		}
	}
	if err := check.Err(); err != nil {
		return Profile{}, err
	}
	if _, err := s.pool.Exec(ctx,
		`UPDATE users SET language = $2, theme = $3, currency = $4, timezone = $5, muted_notices = $6, updated_at = now() WHERE id = $1`,
		a.UserID, user.Language, user.Theme, user.Currency, user.Timezone, user.MutedNotices); err != nil {
		return Profile{}, fmt.Errorf("update settings: %w", err)
	}
	s.publisher.Publish(a.UserID, "account")
	return s.Profile(ctx, a)
}

// validTimezone accepts IANA names. "Local" would mean the server's own zone.
func validTimezone(name string) bool {
	_, err := time.LoadLocation(name)
	return err == nil && name != "" && name != "Local"
}

// Wipe deletes everything the user recorded and returns the account to its first-day
// state. Sessions and settings stay. In production it does not exist.
func (s *Service) Wipe(ctx context.Context, a actor.Actor) error {
	if !s.canWipe {
		return apperr.Missing("The page")
	}
	err := postgres.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, a.UserID); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		// Children first: only some references cascade.
		for _, table := range []string{
			"notices", "notice_keys", "ai_messages", "ai_deleted_usage", "ai_memories", "change_sets", "transactions", "wallet_transfers", "wallet_adjustments",
			"debt_entries", "debt_people", "goal_entries", "goals", "quick_entries", "recurring_rules",
			"ignored_payments", "category_limits", "categories", "wallets",
		} {
			if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE user_id = $1`, a.UserID); err != nil {
				return fmt.Errorf("wipe %s: %w", table, err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET notices_checked_on = NULL WHERE id = $1`, a.UserID); err != nil {
			return fmt.Errorf("reset notices_checked_on: %w", err)
		}
		return s.seeder.Seed(ctx, tx, a.UserID)
	})
	if err != nil {
		return err
	}
	s.publisher.Publish(a.UserID, "everything")
	return nil
}
