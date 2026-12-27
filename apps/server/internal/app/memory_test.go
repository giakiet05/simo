package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/config"
)

func TestMemoryEndpointsAndLifecycle(t *testing.T) {
	h, _ := startAI(t, testAI)
	user := h.signIn("mem-owner")
	other := h.signIn("mem-other")

	// Empty list returns items: [] and limit: 50.
	initial := user.ok("GET", "/ai/memories", nil)
	assert.EqualValues(t, 50, initial["limit"])
	assert.Empty(t, items(initial))

	// Create, update, delete, and undo delete.
	created, createUndo := user.changed("POST", "/ai/memories", object{"content": "Quẹt thẻ là ví TPBank"})
	require.NotEmpty(t, createUndo)
	id := created["id"].(string)
	assert.Equal(t, "Quẹt thẻ là ví TPBank", created["content"])

	updated, updateUndo := user.changed("PATCH", "/ai/memories/"+id, object{"content": "Quẹt thẻ là ví VCB"})
	require.NotEmpty(t, updateUndo)
	assert.Equal(t, "Quẹt thẻ là ví VCB", updated["content"])

	// Another user cannot edit or delete.
	other.fails("NOT_FOUND", "PATCH", "/ai/memories/"+id, object{"content": "Other"})
	other.fails("NOT_FOUND", "DELETE", "/ai/memories/"+id, nil)

	// Deleting chat messages keeps memories intact.
	user.ok("DELETE", "/ai/messages", nil)
	listed := items(user.ok("GET", "/ai/memories", nil))
	require.Len(t, listed, 1)
	assert.Equal(t, "Quẹt thẻ là ví VCB", listed[0]["content"])

	// Delete and undo restores memory.
	_, deleteUndo := user.changed("DELETE", "/ai/memories/"+id, nil)
	require.NotEmpty(t, deleteUndo)
	assert.Empty(t, items(user.ok("GET", "/ai/memories", nil)))

	user.ok("POST", "/undo/"+deleteUndo, nil)
	restored := items(user.ok("GET", "/ai/memories", nil))
	require.Len(t, restored, 1)
	assert.Equal(t, "Quẹt thẻ là ví VCB", restored[0]["content"])

	// Wipe deletes memories.
	user.ok("POST", "/me/wipe", object{"confirm": "DELETE"})
	assert.Empty(t, items(user.ok("GET", "/ai/memories", nil)))
}

func TestMemoryInPromptAndCacheStability(t *testing.T) {
	h, model := startAI(t, testAI)
	alice := h.signIn("mem-alice")
	bob := h.signIn("mem-bob")

	first := alice.ok("POST", "/ai/memories", object{"content": "Quẹt thẻ là ví TPBank"})["id"].(string)
	second := alice.ok("POST", "/ai/memories", object{"content": "Lương 18 triệu, về ngày 5"})["id"].(string)
	// Editing the first memory changes its updated_at, but prompt order must stay by created_at.
	alice.ok("PATCH", "/ai/memories/"+first, object{"content": "Quẹt thẻ là ví Techcombank"})

	model.play(says("ok"))
	alice.ask(newID(), "chào")
	aliceReq := model.seen()[0]

	model.play(says("ok"))
	bob.ask(newID(), "chào")
	bobReq := model.seen()[0]

	// Instructions (first system message) must be identical across users.
	require.GreaterOrEqual(t, len(aliceReq.Messages), 2)
	require.GreaterOrEqual(t, len(bobReq.Messages), 2)
	assert.Equal(t, aliceReq.Messages[0].Content, bobReq.Messages[0].Content)
	assert.True(t, aliceReq.Messages[0].Reusable)
	assert.True(t, aliceReq.Messages[1].Reusable)

	// Memories sit in the second system message (reference data), ordered by created_at.
	_, rawJSON, ok := strings.Cut(aliceReq.Messages[1].Content, "Reference data:\n")
	require.True(t, ok)
	var ref struct {
		Memories []struct {
			ID      string `json:"id"`
			Text    string `json:"text"`
			SavedOn string `json:"saved_on"`
		} `json:"memories"`
	}
	require.NoError(t, json.Unmarshal([]byte(rawJSON), &ref))
	require.Len(t, ref.Memories, 2)
	assert.Equal(t, first, ref.Memories[0].ID)
	assert.Equal(t, "Quẹt thẻ là ví Techcombank", ref.Memories[0].Text)
	assert.NotEmpty(t, ref.Memories[0].SavedOn)
	assert.Equal(t, second, ref.Memories[1].ID)
}

func TestMemoryUnavailableWhenAIDisabled(t *testing.T) {
	h := startWith(t, config.AI{Enabled: false}, nil)
	user := h.signIn("mem-off")

	user.fails("AI_UNAVAILABLE", "GET", "/ai/memories", nil)
	user.fails("AI_UNAVAILABLE", "POST", "/ai/memories", object{"content": "Test"})
	user.fails("AI_UNAVAILABLE", "PATCH", "/ai/memories/"+newID(), object{"content": "Test"})
	user.fails("AI_UNAVAILABLE", "DELETE", "/ai/memories/"+newID(), nil)
}
