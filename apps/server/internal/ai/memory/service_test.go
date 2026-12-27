package memory_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/actor"
	"simo/server/internal/ai/memory"
	"simo/server/internal/apperr"
	"simo/server/internal/events"
	"simo/server/internal/postgres"
	"simo/server/internal/testdb"
	"simo/server/internal/undo"
)

func setup(t *testing.T) (*memory.Service, *undo.Manager, actor.Actor, actor.Actor) {
	t.Helper()
	ctx := context.Background()
	pool := testdb.Open(t)
	changes := undo.NewManager(pool, events.NewHub())
	svc := memory.NewService(pool, changes)
	newActor := func(sub string) actor.Actor {
		id, err := postgres.Scalar[uuid.UUID](ctx, pool,
			`INSERT INTO users (google_sub, email) VALUES ($1, $2) RETURNING id`, sub, sub+"@example.test")
		require.NoError(t, err)
		return actor.Actor{UserID: id, Location: time.UTC, Currency: "VND", Language: "vi", Source: actor.App, Now: time.Now()}
	}
	return svc, changes, newActor("u1"), newActor("u2")
}

func assertDetail(t *testing.T, err error, field, code string) {
	t.Helper()
	var target *apperr.Error
	require.ErrorAs(t, err, &target)
	assert.Equal(t, apperr.ValidationFailed, target.Code)
	assert.Contains(t, target.Details, apperr.Detail{Field: field, Code: code})
}

func TestCleanAndValidation(t *testing.T) {
	ctx := context.Background()
	svc, _, user, _ := setup(t)

	// Empty and whitespace-only.
	_, _, _, err := svc.Create(ctx, user, memory.New{Content: "  \n\t  "})
	assertDetail(t, err, "content", "REQUIRED")

	// Collapse spaces and line breaks.
	item, undoID, isNew, err := svc.Create(ctx, user, memory.New{Content: "  Quẹt   thẻ\n\tlà   ví TPBank  "})
	require.NoError(t, err)
	assert.True(t, isNew)
	assert.NotNil(t, undoID)
	assert.Equal(t, "Quẹt thẻ là ví TPBank", item.Content)

	// Exactly 200 accented characters passes.
	long200 := strings.Repeat("ế", 200)
	item200, _, isNew, err := svc.Create(ctx, user, memory.New{Content: long200})
	require.NoError(t, err)
	assert.True(t, isNew)
	assert.Equal(t, long200, item200.Content)

	// 201 accented characters fails.
	_, _, _, err = svc.Create(ctx, user, memory.New{Content: strings.Repeat("ế", 201)})
	assertDetail(t, err, "content", "TOO_LONG")
}

func TestDuplicateContent(t *testing.T) {
	ctx := context.Background()
	svc, _, user, _ := setup(t)

	first, undoID, isNew, err := svc.Create(ctx, user, memory.New{Content: "Quẹt thẻ là ví TPBank"})
	require.NoError(t, err)
	assert.True(t, isNew)
	assert.NotNil(t, undoID)

	// Same text differing only in case, accents, and extra spaces.
	dup, dupUndo, dupNew, err := svc.Create(ctx, user, memory.New{Content: "  quet   the la vi tpbank "})
	require.NoError(t, err)
	assert.False(t, dupNew)
	assert.Nil(t, dupUndo)
	assert.Equal(t, first.ID, dup.ID)
	assert.Equal(t, first.Content, dup.Content)
}

func TestSensitiveFilter(t *testing.T) {
	ctx := context.Background()
	svc, _, user, _ := setup(t)

	rejected := []string{
		"Số thẻ 9704 1234 5678 9012",
		"Số thẻ 9704-1234-5678-9012",
		"Tài khoản 123456789",
		"CCCD 079200012345",
		"Số thẻ là [REDACTED]",
		"PIN [redacted]",
		"Mã [CARD REDACTED]",
	}
	for _, text := range rejected {
		_, _, _, err := svc.Create(ctx, user, memory.New{Content: text})
		assertDetail(t, err, "content", "SENSITIVE")
	}

	allowed := []string{
		"Tiết kiệm 100,000,000đ mua xe",
		"Mục tiêu 100.000.000 cuối năm",
		"Lương về ngày 5, 18 triệu",
		"Mã phòng 12345678",
	}
	for _, text := range allowed {
		_, _, isNew, err := svc.Create(ctx, user, memory.New{Content: text})
		require.NoError(t, err, text)
		assert.True(t, isNew, text)
	}
}

func TestLimitAndConcurrentCreate(t *testing.T) {
	ctx := context.Background()
	svc, _, user, _ := setup(t)

	// Fill 49 slots.
	for i := range memory.Limit - 1 {
		_, _, isNew, err := svc.Create(ctx, user, memory.New{Content: fmt.Sprintf("Fact number %d", i+1)})
		require.NoError(t, err)
		require.True(t, isNew)
	}

	// Race two creates for the 50th slot.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _, _, errs[idx] = svc.Create(ctx, user, memory.New{Content: fmt.Sprintf("Final fact %d", idx)})
		}(i)
	}
	wg.Wait()

	succeeded := 0
	var limitErr error
	for _, err := range errs {
		if err == nil {
			succeeded++
		} else {
			limitErr = err
		}
	}
	assert.Equal(t, 1, succeeded, "exactly one concurrent create should take slot 50")
	assertDetail(t, limitErr, "memories", "LIMIT_REACHED")

	all, err := svc.List(ctx, user)
	require.NoError(t, err)
	assert.Len(t, all, memory.Limit)
}

func TestUndoAndOwnership(t *testing.T) {
	ctx := context.Background()
	svc, changes, user1, user2 := setup(t)

	// Create and undo create.
	created, createUndo, isNew, err := svc.Create(ctx, user1, memory.New{Content: "Lương 18 triệu"})
	require.NoError(t, err)
	require.True(t, isNew)
	require.NotNil(t, createUndo)

	require.NoError(t, changes.Undo(ctx, user1, *createUndo))
	list, err := svc.List(ctx, user1)
	require.NoError(t, err)
	assert.Empty(t, list)

	// Recreate, update, and undo update.
	created, _, _, err = svc.Create(ctx, user1, memory.New{Content: "Lương 18 triệu"})
	require.NoError(t, err)
	updated, updateUndo, err := svc.Update(ctx, user1, created.ID, memory.Patch{Content: "Lương 20 triệu"})
	require.NoError(t, err)
	require.NotNil(t, updateUndo)
	assert.Equal(t, "Lương 20 triệu", updated.Content)

	// Another user cannot read, update or delete.
	_, err = svc.Get(ctx, user2, created.ID)
	assert.True(t, apperr.Is(err, apperr.NotFound))
	_, _, err = svc.Update(ctx, user2, created.ID, memory.Patch{Content: "Hacked"})
	assert.True(t, apperr.Is(err, apperr.NotFound))
	_, err = svc.Delete(ctx, user2, created.ID)
	assert.True(t, apperr.Is(err, apperr.NotFound))

	// Undo update restores original content.
	require.NoError(t, changes.Undo(ctx, user1, *updateUndo))
	reverted, err := svc.Get(ctx, user1, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "Lương 18 triệu", reverted.Content)

	// Delete and undo delete.
	deleteUndo, err := svc.Delete(ctx, user1, created.ID)
	require.NoError(t, err)
	require.NotNil(t, deleteUndo)
	_, err = svc.Get(ctx, user1, created.ID)
	assert.True(t, apperr.Is(err, apperr.NotFound))

	require.NoError(t, changes.Undo(ctx, user1, *deleteUndo))
	restored, err := svc.Get(ctx, user1, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "Lương 18 triệu", restored.Content)
}
