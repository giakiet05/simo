// Package tools exposes the application's services to the model. Tools call the same
// service methods as the REST handlers, so both obey the same rules.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/money"
)

// Card is a visual result for the client. docs/ai-assistant-design.md lists the types.
type Card struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

// Result separates what the model reads from what the client draws.
type Result struct {
	Data   any
	Card   *Card
	UndoID *uuid.UUID
}

// Tool is one capability of the assistant.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
	// Writes says the tool changes data.
	Writes bool
	// Confirm says the user must agree before the tool runs.
	Confirm bool

	run     func(ctx context.Context, a actor.Actor, arguments json.RawMessage, trusted bool) (Result, error)
	prepare func(context.Context, actor.Actor, json.RawMessage) (Prepared, error)
	// revise replaces the content of a pending proposal with the user's edited version.
	// It is nil for tools whose proposals cannot be edited.
	revise  func(ctx context.Context, a actor.Actor, edited json.RawMessage) (Prepared, error)
	touches func(json.RawMessage) int
}

// Prepared is a change waiting for the user's decision.
type Prepared struct {
	// Arguments are stored and used when the user agrees.
	Arguments json.RawMessage
	// Preview shows what would happen.
	Preview any
	// Card is the card type to emit; empty defaults to "confirm".
	Card string
	// Replaces is the pending action id cancelled when this proposal is recorded.
	Replaces *uuid.UUID
	// CancelPrior cancels any earlier pending proposals of the same tool for this user.
	CancelPrior bool
}

// Run executes the tool. Arguments come from the model, so they are checked strictly;
// the actor comes from the session and never from the arguments.
func (t *Tool) Run(ctx context.Context, a actor.Actor, arguments json.RawMessage) (Result, error) {
	return t.run(ctx, a, arguments, false)
}

// RunPrepared executes a change the user agreed to, with the arguments from Prepare.
func (t *Tool) RunPrepared(ctx context.Context, a actor.Actor, arguments json.RawMessage) (Result, error) {
	return t.run(ctx, a, arguments, true)
}

// Prepare validates a change that needs confirmation and describes it.
func (t *Tool) Prepare(ctx context.Context, a actor.Actor, arguments json.RawMessage) (Prepared, error) {
	if t.prepare == nil {
		return Prepared{Arguments: arguments, Preview: map[string]any{"arguments": arguments}}, nil
	}
	return t.prepare(ctx, a, arguments)
}

// CanRevise reports whether a pending proposal of this tool accepts user edits on confirm.
func (t *Tool) CanRevise() bool { return t.revise != nil }

// Revise validates and prepares a user-edited version of a pending proposal.
func (t *Tool) Revise(ctx context.Context, a actor.Actor, edited json.RawMessage) (Prepared, error) {
	if t.revise == nil {
		return Prepared{}, malformed("This action cannot be edited.")
	}
	return t.revise(ctx, a, edited)
}

// Touches counts the existing records the call would modify.
func (t *Tool) Touches(arguments json.RawMessage) int {
	if t.touches == nil {
		return 0
	}
	return t.touches(arguments)
}

// fields documents the arguments the model may send. Keys are JSON paths such as
// "items.amount"; a trailing "!" marks a required one and "enum(a,b)" at the start of
// the text limits its values. Arguments not listed here are hidden from the model and
// refused.
type fields map[string]string

// define builds a tool around a typed function.
func define[I any](name, description string, documented fields, run func(context.Context, actor.Actor, I) (Result, error)) *Tool {
	kind := reflect.TypeFor[I]()
	used := map[string]bool{}
	schema := objectSchema(kind, documented, "", used)
	for path := range documented {
		if !used[path] {
			panic(fmt.Sprintf("tool %s documents unknown argument %q", name, path))
		}
	}
	tool := &Tool{Name: name, Description: description, Schema: schema}
	tool.run = func(ctx context.Context, a actor.Actor, arguments json.RawMessage, trusted bool) (Result, error) {
		if !trusted {
			if err := verify(arguments, schema); err != nil {
				return Result{}, err
			}
		}
		var input I
		if err := json.Unmarshal(arguments, &input); err != nil {
			return Result{}, malformed(err.Error())
		}
		return run(ctx, a, input)
	}
	return tool
}

// writes marks a tool that changes existing records; count may be nil for creations.
func (t *Tool) writes(count func(json.RawMessage) int) *Tool {
	t.Writes, t.touches = true, count
	return t
}

// confirmed marks a tool that always asks first and describes the change with preview.
func confirmed[I any](tool *Tool, preview func(context.Context, actor.Actor, I) (any, error)) *Tool {
	tool.Confirm = true
	return previewed(tool, preview)
}

// previewed describes a change that needs confirmation when it touches many records.
func previewed[I any](tool *Tool, preview func(context.Context, actor.Actor, I) (any, error)) *Tool {
	tool.Writes = true
	tool.prepare = func(ctx context.Context, a actor.Actor, arguments json.RawMessage) (Prepared, error) {
		if err := verify(arguments, tool.Schema); err != nil {
			return Prepared{}, err
		}
		var input I
		if err := json.Unmarshal(arguments, &input); err != nil {
			return Prepared{}, malformed(err.Error())
		}
		shown, err := preview(ctx, a, input)
		return Prepared{Arguments: arguments, Preview: shown}, err
	}
	return tool
}

// one counts a single modified record.
func one(json.RawMessage) int { return 1 }

// verify refuses arguments the schema does not offer.
func verify(arguments json.RawMessage, schema map[string]any) error {
	var values map[string]any
	if err := json.Unmarshal(arguments, &values); err != nil {
		return malformed("arguments must be a JSON object")
	}
	if problem := unexpected(values, schema, ""); problem != "" {
		return malformed(problem)
	}
	return nil
}

func malformed(message string) error { return apperr.New(apperr.Malformed, message) }

// unexpected reports arguments missing from or unknown to the schema.
func unexpected(value any, schema map[string]any, path string) string {
	switch typed := value.(type) {
	case map[string]any:
		properties, isObject := schema["properties"].(map[string]any)
		if !isObject {
			return path + " must not be an object"
		}
		for name, inner := range typed {
			child, known := properties[name].(map[string]any)
			if !known {
				return "unknown argument " + path + name
			}
			if problem := unexpected(inner, child, path+name+"."); problem != "" {
				return problem
			}
		}
		for _, name := range schema["required"].([]string) {
			if _, given := typed[name]; !given {
				return "missing argument " + path + name
			}
		}
	case []any:
		if child, isArray := schema["items"].(map[string]any); isArray {
			for _, inner := range typed {
				if problem := unexpected(inner, child, path); problem != "" {
					return problem
				}
			}
		}
	}
	return ""
}

var (
	moneyType = reflect.TypeFor[money.Amount]()
	dateType  = reflect.TypeFor[calendar.Date]()
	monthType = reflect.TypeFor[calendar.Month]()
	idType    = reflect.TypeFor[uuid.UUID]()
)

// objectSchema describes the documented fields of a struct, including embedded ones.
func objectSchema(kind reflect.Type, documented fields, prefix string, used map[string]bool) map[string]any {
	properties := map[string]any{}
	required := []string{}
	var visit func(reflect.Type)
	visit = func(kind reflect.Type) {
		for index := range kind.NumField() {
			field := kind.Field(index)
			if field.Anonymous {
				visit(field.Type)
				continue
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			path := prefix + name
			description, known := documented[path]
			if !known {
				if description, known = documented[path+"!"]; !known {
					continue
				}
				required = append(required, name)
				used[path+"!"] = true
			}
			used[path] = true
			property := fieldSchema(field.Type, documented, path, used)
			if options, rest, isEnum := strings.Cut(strings.TrimPrefix(description, "enum("), ")"); isEnum && strings.HasPrefix(description, "enum(") {
				property["enum"], description = strings.Split(options, ","), strings.TrimSpace(rest)
			}
			if description != "" {
				property["description"] = description
			}
			properties[name] = property
		}
	}
	visit(kind)
	slices.Sort(required)
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

// fieldSchema maps a Go type to JSON schema.
func fieldSchema(kind reflect.Type, documented fields, path string, used map[string]bool) map[string]any {
	switch {
	case kind == moneyType:
		return map[string]any{"type": "string", "pattern": `^-?\d+(\.\d{1,2})?$`}
	case kind == dateType:
		return map[string]any{"type": "string", "format": "date"}
	case kind == monthType:
		return map[string]any{"type": "string", "pattern": `^\d{4}-\d{2}$`}
	case kind == idType:
		return map[string]any{"type": "string", "format": "uuid"}
	case kind.Kind() == reflect.Pointer:
		return fieldSchema(kind.Elem(), documented, path, used)
	case kind.Kind() == reflect.Slice:
		return map[string]any{"type": "array", "items": fieldSchema(kind.Elem(), documented, path, used)}
	case kind.Kind() == reflect.Struct && strings.HasPrefix(kind.Name(), "Field["):
		// An optional field of a partial update, where null clears the value.
		inner := fieldSchema(kind.Field(1).Type, documented, path, used)
		inner["type"] = []string{inner["type"].(string), "null"}
		return inner
	case kind.Kind() == reflect.Struct:
		return objectSchema(kind, documented, path+".", used)
	case kind.Kind() == reflect.Bool:
		return map[string]any{"type": "boolean"}
	case kind.Kind() == reflect.String:
		return map[string]any{"type": "string"}
	}
	return map[string]any{"type": "integer"}
}
