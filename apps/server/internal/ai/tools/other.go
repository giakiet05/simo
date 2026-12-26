package tools

import (
	"context"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/export"
)

const (
	// The icons each form offers, from packages/shared/icons.json. TestIconsMatchTheForms compares them.
	categoryIcons = "enum(food,coffee,beer,cart,bag,shirt,car,motorbike,fuel,plane,suitcase,house,bulb,drop,wifi,bill,wrench,mobile,film,game,music,dumbbell,heart,pill,school,baby,people,paw,gift,money)"
	walletIcons   = "enum(money,wallet,card,bank,phone,coin,piggy,safe,gold,growth,chart,percent,shield,briefcase,gift,house,car,plane,mobile,school,baby,heart,people,paw,bag,cart,suitcase,charity,star,box)"
	goalIcons     = "enum(mobile,laptop,camera,car,motorbike,bike,house,sofa,plane,suitcase,school,book,ring,baby,gift,gem,piggy,gold,growth,shield,money,heart,dumbbell,game,headphones,shirt,tv,paw,people,star)"
	colorText     = "Hex color. Pick a fitting one of pink #D22F74, red #CF2E3C, orange #E0531A, yellow #C98A06, brown #9A5B22, green #1F9254, blue #2469D6, purple #7A45D1, gray #5F6C78."
)

// screenInput is the argument of screen_open.
type screenInput struct {
	Screen string          `json:"screen"`
	ID     *uuid.UUID      `json:"id"`
	Month  *calendar.Month `json:"month"`
}

// exportInput is the argument of export_create.
type exportInput struct {
	Format string         `json:"format"`
	From   *calendar.Date `json:"from"`
	To     *calendar.Date `json:"to"`
}

// choice is one answer the user can tap.
type choice struct {
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

// choiceInput is the argument of choice_ask.
type choiceInput struct {
	Options []choice `json:"options"`
}

// otherTools cover undo, navigation, files and questions.
func (s Services) otherTools() []*Tool {
	return []*Tool{
		define("undo", "Undo an earlier change using its undo_id from a previous result.",
			fields{"undo_id!": ""},
			func(ctx context.Context, a actor.Actor, input struct {
				UndoID uuid.UUID `json:"undo_id"`
			}) (Result, error) {
				err := s.Changes.Undo(ctx, a, input.UndoID)
				return saved("undone", map[string]any{"undo_id": input.UndoID}, nil), err
			}).writes(one),
		define("screen_open", "Offer a button that opens a screen of the app.",
			fields{"screen!": "enum(overview,transactions,stats,wallets,categories,debts,goals,recurring,quick_entries,settings,export)", "id": "A record on that screen.", "month": "YYYY-MM"},
			func(_ context.Context, _ actor.Actor, input screenInput) (Result, error) {
				return Result{Data: map[string]any{"offered": true}, Card: &Card{Type: "screen", Payload: input}}, nil
			}),
		define("export_create", "Offer a file with income and expenses to download.",
			fields{"format!": "enum(xlsx,pdf,csv)", "from": "Omit both dates for everything.", "to": ""},
			func(_ context.Context, _ actor.Actor, input exportInput) (Result, error) {
				err := export.Request{Format: input.Format, From: input.From, To: input.To}.Validate()
				return Result{Data: map[string]any{"offered": true}, Card: &Card{Type: "export", Payload: input}}, err
			}),
		define("choice_ask", "Show answers to tap when something matches several records, such as two people with the same name. Ask the question in your reply.",
			fields{"options!": "2 to 6 answers.", "options.label!": "Sent as the user's answer.", "options.detail": "What tells them apart, such as a balance."},
			func(_ context.Context, _ actor.Actor, input choiceInput) (Result, error) {
				if len(input.Options) < 2 || len(input.Options) > 6 {
					return Result{}, apperr.Invalid("options", "OUT_OF_RANGE")
				}
				return Result{Data: map[string]any{"shown": true, "next": "The options are on screen as buttons. Ask one short question without repeating them."}, Card: &Card{Type: "choices", Payload: input}}, nil
			}),
	}
}
