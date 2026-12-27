// Package apperr defines the errors that business code reports to callers.
package apperr

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

// Code identifies an error for clients. Clients translate codes, never messages.
type Code string

// Codes listed in docs/api.md.
const (
	Malformed         Code = "MALFORMED_REQUEST"
	Unauthenticated   Code = "UNAUTHENTICATED"
	OriginRejected    Code = "ORIGIN_REJECTED"
	NotInvited        Code = "NOT_INVITED"
	NotFound          Code = "NOT_FOUND"
	IDConflict        Code = "ID_CONFLICT"
	NameTaken         Code = "NAME_TAKEN"
	UndoStale         Code = "UNDO_STALE"
	WalletNegative    Code = "WALLET_WOULD_BE_NEGATIVE"
	ActionNotPending  Code = "ACTION_NOT_PENDING"
	ValidationFailed  Code = "VALIDATION_FAILED"
	RateLimited       Code = "RATE_LIMITED"
	AIUnavailable     Code = "AI_UNAVAILABLE"
	AlreadyResponding Code = "AI_BUSY"
	Internal          Code = "INTERNAL"
)

// Detail points at one invalid field.
type Detail struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

// Error is a failure the caller can act on.
type Error struct {
	Code    Code
	Message string
	Details []Detail
}

// Error implements the error interface.
func (e *Error) Error() string {
	if len(e.Details) == 0 {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s %v", e.Code, e.Message, e.Details)
}

// New builds an error without field details.
func New(code Code, message string) *Error { return &Error{Code: code, Message: message} }

// Missing reports that a named record does not exist or belongs to someone else.
func Missing(what string) *Error { return New(NotFound, what+" was not found.") }

// Invalid builds a validation error for one field.
func Invalid(field, code string) *Error {
	return &Error{Code: ValidationFailed, Message: "Invalid input.", Details: []Detail{{field, code}}}
}

// Is reports whether err carries the given code.
func Is(err error, code Code) bool {
	var target *Error
	return errors.As(err, &target) && target.Code == code
}

// Checker collects every invalid field so clients can show them together.
type Checker struct{ details []Detail }

// Require records an invalid field when ok is false.
func (c *Checker) Require(ok bool, field, code string) {
	if !ok {
		c.details = append(c.details, Detail{field, code})
	}
}

// Text records an invalid field when a text is empty (if required) or too long.
func (c *Checker) Text(value, field string, required bool, limit int) {
	c.Require(!required || value != "", field, "REQUIRED")
	c.Require(utf8.RuneCountInString(value) <= limit, field, "TOO_LONG")
}

// Err returns the collected validation error, or nil.
func (c *Checker) Err() error {
	if len(c.details) == 0 {
		return nil
	}
	return &Error{Code: ValidationFailed, Message: "Invalid input.", Details: c.details}
}
