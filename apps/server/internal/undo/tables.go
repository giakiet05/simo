package undo

// table describes a user-owned table that change sets may touch. Table and column
// names in generated SQL come only from here, never from requests.
type table struct {
	resource string // name announced to open apps
	keys     []column
	children []child // rows that must not exist when undo deletes a record
}

type column struct{ name, cast string }

type child struct{ table, column string }

var byID = []column{{"id", "uuid"}}

var tables = map[string]table{
	"transactions":       {resource: "transactions", keys: byID},
	"wallets":            {resource: "wallets", keys: byID},
	"wallet_transfers":   {resource: "transactions", keys: byID},
	"wallet_adjustments": {resource: "wallets", keys: byID},
	"categories": {resource: "categories", keys: byID, children: []child{
		{"transactions", "category_id"}, {"recurring_rules", "category_id"}, {"quick_entries", "category_id"},
	}},
	"category_limits":  {resource: "categories", keys: []column{{"category_id", "uuid"}, {"effective_month", "date"}}},
	"recurring_rules":  {resource: "recurring", keys: byID, children: []child{{"transactions", "recurring_rule_id"}}},
	"ignored_payments": {resource: "recurring", keys: []column{{"key", "text"}}},
	"debt_people":      {resource: "debts", keys: byID, children: []child{{"debt_entries", "person_id"}}},
	"debt_entries":     {resource: "debts", keys: byID},
	"goals":            {resource: "goals", keys: byID, children: []child{{"goal_entries", "goal_id"}}},
	"goal_entries":     {resource: "goals", keys: byID},
	"quick_entries":    {resource: "quick_entries", keys: byID},
	"ai_memories":      {resource: "memories", keys: byID},
}
