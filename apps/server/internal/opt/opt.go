// Package opt distinguishes an absent JSON field from an explicit null in PATCH bodies.
package opt

import "encoding/json"

// Field is an optional JSON field. Set is false when the field was absent.
// Value is nil when the field was null.
type Field[T any] struct {
	Set   bool
	Value *T
}

// Of returns a field holding a value.
func Of[T any](value T) Field[T] { return Field[T]{Set: true, Value: &value} }

// Null returns a field explicitly set to null.
func Null[T any]() Field[T] { return Field[T]{Set: true} }

// IsNull reports an explicit null.
func (f Field[T]) IsNull() bool { return f.Set && f.Value == nil }

// UnmarshalJSON records that the field was present.
func (f *Field[T]) UnmarshalJSON(data []byte) error {
	f.Set, f.Value = true, nil
	if string(data) == "null" {
		return nil
	}
	f.Value = new(T)
	return json.Unmarshal(data, f.Value)
}

// Apply writes a present, non-null value to target.
func (f Field[T]) Apply(target *T) {
	if f.Value != nil {
		*target = *f.Value
	}
}

// ApplyNullable writes the value or nil to target when the field is present.
func (f Field[T]) ApplyNullable(target **T) {
	if f.Set {
		*target = f.Value
	}
}
