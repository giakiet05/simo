package httpserver

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/calendar"
)

// The adapters below turn service methods into handlers, so each module only lists
// its routes and services never see gin.Context.

// Read serves a value that needs only the user.
func Read[O any](fn func(context.Context, actor.Actor) (O, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		result(c)(fn(c.Request.Context(), Actor(c)))
	}
}

// ReadID serves the record named by the :id path parameter.
func ReadID[O any](fn func(context.Context, actor.Actor, uuid.UUID) (O, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if id, ok := ID(c); ok {
			result(c)(fn(c.Request.Context(), Actor(c), id))
		}
	}
}

// ReadMonth serves figures for the month query parameter.
func ReadMonth[O any](fn func(context.Context, actor.Actor, calendar.Month) (O, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if month, ok := Month(c); ok {
			result(c)(fn(c.Request.Context(), Actor(c), month))
		}
	}
}

// ReadIDMonth serves one record with figures for a month.
func ReadIDMonth[O any](fn func(context.Context, actor.Actor, uuid.UUID, calendar.Month) (O, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := ID(c)
		if !ok {
			return
		}
		if month, ok := Month(c); ok {
			result(c)(fn(c.Request.Context(), Actor(c), id, month))
		}
	}
}

// result writes a value or its error.
func result(c *gin.Context) func(any, error) {
	return func(value any, err error) {
		if err != nil {
			Fail(c, err)
			return
		}
		OK(c, value)
	}
}

// Create serves a method that adds a record and reports whether it was new.
func Create[I, O any](fn func(context.Context, actor.Actor, I) (O, *uuid.UUID, bool, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input I
		if !Bind(c, &input) {
			return
		}
		item, undoID, isNew, err := fn(c.Request.Context(), Actor(c), input)
		if err != nil {
			Fail(c, err)
			return
		}
		Created(c, item, undoID, isNew)
	}
}

// CreateUnder serves a method that adds a record below the :id parent.
func CreateUnder[I, O any](fn func(context.Context, actor.Actor, uuid.UUID, I) (O, *uuid.UUID, bool, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input I
		id, ok := ID(c)
		if !ok || !Bind(c, &input) {
			return
		}
		item, undoID, isNew, err := fn(c.Request.Context(), Actor(c), id, input)
		if err != nil {
			Fail(c, err)
			return
		}
		Created(c, item, undoID, isNew)
	}
}

// Change serves a method that applies a body to the user's data.
func Change[I, O any](fn func(context.Context, actor.Actor, I) (O, *uuid.UUID, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input I
		if !Bind(c, &input) {
			return
		}
		item, undoID, err := fn(c.Request.Context(), Actor(c), input)
		if err != nil {
			Fail(c, err)
			return
		}
		Changed(c, item, undoID)
	}
}

// Update serves a method that applies a body to the :id record.
func Update[I, O any](fn func(context.Context, actor.Actor, uuid.UUID, I) (O, *uuid.UUID, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input I
		id, ok := ID(c)
		if !ok || !Bind(c, &input) {
			return
		}
		item, undoID, err := fn(c.Request.Context(), Actor(c), id, input)
		if err != nil {
			Fail(c, err)
			return
		}
		Changed(c, item, undoID)
	}
}

// Delete serves a method that removes the :id record.
func Delete(fn func(context.Context, actor.Actor, uuid.UUID) (*uuid.UUID, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := ID(c)
		if !ok {
			return
		}
		undoID, err := fn(c.Request.Context(), Actor(c), id)
		if err != nil {
			Fail(c, err)
			return
		}
		Changed(c, gin.H{"id": id}, undoID)
	}
}
