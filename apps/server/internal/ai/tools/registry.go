package tools

import (
	"context"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/ai/memory"
	"simo/server/internal/analytics"
	"simo/server/internal/category"
	"simo/server/internal/debt"
	"simo/server/internal/goal"
	"simo/server/internal/recurring"
	"simo/server/internal/transaction"
	"simo/server/internal/undo"
	"simo/server/internal/wallet"
)

// Services are the parts of the application the assistant can reach.
type Services struct {
	Wallets      *wallet.Service
	Categories   *category.Service
	Transactions *transaction.Service
	Rules        *recurring.Service
	Debts        *debt.Service
	Goals        *goal.Service
	Stats        *analytics.Service
	Changes      *undo.Manager
	Memories     *memory.Service
}

// Registry holds every tool in a fixed order, which keeps the provider's prompt cache
// valid between turns.
type Registry struct {
	tools  []*Tool
	byName map[string]*Tool
}

// NewRegistry builds the tools.
func NewRegistry(s Services) *Registry {
	registry := &Registry{byName: map[string]*Tool{}}
	for _, group := range [][]*Tool{s.viewTools(), s.moneyTools(), s.planTools(), s.analysisTools(), s.otherTools(), s.memoryTools()} {
		registry.tools = append(registry.tools, group...)
	}
	for _, tool := range registry.tools {
		if registry.byName[tool.Name] != nil {
			panic("duplicate tool " + tool.Name)
		}
		registry.byName[tool.Name] = tool
	}
	return registry
}

// All returns the tools in order.
func (r *Registry) All() []*Tool { return r.tools }

// Get returns a tool, or nil when the model invented the name.
func (r *Registry) Get(name string) *Tool { return r.byName[name] }

// byID is the argument of tools that need only a record.
type byID struct {
	ID uuid.UUID `json:"id"`
}

// optionalID asks for one record when set and for the whole list otherwise.
type optionalID struct {
	ID *uuid.UUID `json:"id"`
	shown
}

// shown is part of every reading tool.
type shown struct {
	Show bool `json:"show"`
}

const (
	showText  = "true when the user asked to see this; false when you only need the numbers to reason"
	moneyText = "Decimal text without separators, for example 45000."
	dateText  = "YYYY-MM-DD. Omit for today."
)

// card returns a card only when the user should see it.
func (s shown) card(kind string, payload any) *Card {
	if !s.Show {
		return nil
	}
	return &Card{Type: kind, Payload: payload}
}

// saved is the result of a change.
func saved(kind string, payload any, undoID *uuid.UUID) Result {
	return Result{Data: payload, Card: &Card{Type: kind, Payload: payload}, UndoID: undoID}
}

// Named is the card content of simple changes: a name with an icon and an amount.
type Named struct {
	Operation string  `json:"operation"`
	Name      string  `json:"name"`
	Icon      *string `json:"icon,omitempty"`
	Color     *string `json:"color,omitempty"`
	Amount    any     `json:"amount,omitempty"`
	Kind      string  `json:"kind,omitempty"`
	Detail    string  `json:"detail,omitempty"`
}

// deletion builds a tool that removes one record after the user agrees.
func deletion(name, description string, load func(context.Context, actor.Actor, uuid.UUID) (Named, error),
	remove func(context.Context, actor.Actor, uuid.UUID) (*uuid.UUID, error)) *Tool {
	preview := func(ctx context.Context, a actor.Actor, input byID) (any, error) {
		item, err := load(ctx, a, input.ID)
		item.Operation = name
		return item, err
	}
	return confirmed(define(name, description, fields{"id!": ""}, func(ctx context.Context, a actor.Actor, input byID) (Result, error) {
		item, err := load(ctx, a, input.ID)
		if err != nil {
			return Result{}, err
		}
		item.Operation = name
		undoID, err := remove(ctx, a, input.ID)
		if err != nil {
			return Result{}, err
		}
		return saved("changed", item, undoID), nil
	}), preview)
}
