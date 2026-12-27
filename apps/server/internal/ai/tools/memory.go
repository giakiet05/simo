package tools

import (
	"context"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/ai/memory"
)

// memorySaveInput is the argument of memory_save.
type memorySaveInput struct {
	ID      *uuid.UUID `json:"id"`
	Content string     `json:"content"`
}

// memoryTools manage lasting facts and preferences remembered across chats.
func (s Services) memoryTools() []*Tool {
	return []*Tool{
		define("memory_save", "Remember one lasting fact or preference for every later chat.",
			fields{"content!": "One short fact in the user's language, at most 200 characters.", "id": "The memory to replace."},
			func(ctx context.Context, a actor.Actor, input memorySaveInput) (Result, error) {
				var (
					item   memory.Memory
					undoID *uuid.UUID
					err    error
				)
				if input.ID != nil {
					item, undoID, err = s.Memories.Update(ctx, a, *input.ID, memory.Patch{Content: input.Content})
				} else {
					item, undoID, _, err = s.Memories.Create(ctx, a, memory.New{Content: input.Content})
				}
				return saved("memory_saved", item, undoID), err
			}).writes(nil),
		define("memory_delete", "Forget one memory.",
			fields{"id!": ""},
			func(ctx context.Context, a actor.Actor, input byID) (Result, error) {
				item, err := s.Memories.Get(ctx, a, input.ID)
				if err != nil {
					return Result{}, err
				}
				undoID, err := s.Memories.Delete(ctx, a, input.ID)
				return saved("memory_deleted", item, undoID), err
			}).writes(one),
	}
}
