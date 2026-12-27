// Package httpserver holds the response format, middleware and request helpers
// shared by every module's handlers.
package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
)

const (
	requestIDKey = "request_id"
	actorKey     = "actor"
	errorKey     = "failure"
)

// Meta accompanies successful responses.
type Meta struct {
	RequestID  string     `json:"request_id"`
	UndoID     *uuid.UUID `json:"undo_id,omitempty"`
	NextCursor *string    `json:"next_cursor,omitempty"`
}

// OK writes a successful response.
func OK(c *gin.Context, data any) { write(c, http.StatusOK, data, Meta{}) }

// Changed writes the result of a change. undoID is nil when nothing changed.
func Changed(c *gin.Context, data any, undoID *uuid.UUID) {
	write(c, http.StatusOK, data, Meta{UndoID: undoID})
}

// Created writes a created record, or 200 when the same record already existed.
func Created(c *gin.Context, data any, undoID *uuid.UUID, isNew bool) {
	status := http.StatusCreated
	if !isNew {
		status = http.StatusOK
	}
	write(c, status, data, Meta{UndoID: undoID})
}

// Page writes one page of a list.
func Page(c *gin.Context, data any, nextCursor string) {
	meta := Meta{}
	if nextCursor != "" {
		meta.NextCursor = &nextCursor
	}
	write(c, http.StatusOK, data, meta)
}

func write(c *gin.Context, status int, data any, meta Meta) {
	meta.RequestID = c.GetString(requestIDKey)
	c.JSON(status, gin.H{"success": true, "data": data, "meta": meta})
}

// statuses maps error codes to HTTP statuses. Unlisted codes are 500.
var statuses = map[apperr.Code]int{
	apperr.Malformed:         http.StatusBadRequest,
	apperr.Unauthenticated:   http.StatusUnauthorized,
	apperr.OriginRejected:    http.StatusForbidden,
	apperr.NotInvited:        http.StatusForbidden,
	apperr.NotFound:          http.StatusNotFound,
	apperr.IDConflict:        http.StatusConflict,
	apperr.NameTaken:         http.StatusConflict,
	apperr.UndoStale:         http.StatusConflict,
	apperr.WalletNegative:    http.StatusConflict,
	apperr.ActionNotPending:  http.StatusConflict,
	apperr.AlreadyResponding: http.StatusConflict,
	apperr.ValidationFailed:  http.StatusUnprocessableEntity,
	apperr.RateLimited:       http.StatusTooManyRequests,
	apperr.AIUnavailable:     http.StatusServiceUnavailable,
}

// Fail writes an error response and stops the handler chain. Unexpected errors are
// logged by the logging middleware and hidden from the client.
func Fail(c *gin.Context, err error) {
	var known *apperr.Error
	if !errors.As(err, &known) {
		c.Set(errorKey, err)
		known = apperr.New(apperr.Internal, "Something went wrong.")
	}
	status, listed := statuses[known.Code]
	if !listed {
		status = http.StatusInternalServerError
	}
	details := known.Details
	if details == nil {
		details = []apperr.Detail{}
	}
	c.AbortWithStatusJSON(status, gin.H{"success": false, "error": gin.H{
		"code": known.Code, "message": known.Message, "details": details, "request_id": c.GetString(requestIDKey),
	}})
}

// Bind decodes a JSON body strictly: unknown fields and trailing data are rejected.
// It writes the error response and returns false on failure.
func Bind(c *gin.Context, target any) bool {
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		slog.DebugContext(c.Request.Context(), "request body rejected", "error", err)
		Fail(c, apperr.New(apperr.Malformed, "The request body is not valid."))
		return false
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		Fail(c, apperr.New(apperr.Malformed, "The request body has trailing data."))
		return false
	}
	return true
}

// ID reads the :id path parameter. It writes the error response on failure.
func ID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		Fail(c, apperr.New(apperr.Malformed, "The id is not a UUID."))
		return uuid.Nil, false
	}
	return id, true
}

// Month reads the month query parameter, defaulting to the user's current month.
func Month(c *gin.Context) (calendar.Month, bool) {
	text := c.Query("month")
	if text == "" {
		return Actor(c).Today().Month(), true
	}
	month, err := calendar.ParseMonth(text)
	if err != nil {
		Fail(c, apperr.New(apperr.Malformed, "month must be YYYY-MM."))
		return month, false
	}
	return month, true
}

// SetActor stores the authenticated user.
func SetActor(c *gin.Context, a actor.Actor) { c.Set(actorKey, a) }

// Actor returns the authenticated user. It panics when called on a public route,
// which is a programming error.
func Actor(c *gin.Context) actor.Actor { return c.MustGet(actorKey).(actor.Actor) }

// StartStream sends server-sent event headers.
func StartStream(c *gin.Context) {
	header := c.Writer.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Accel-Buffering", "no") // nginx would otherwise hold events back
	c.Writer.WriteHeader(http.StatusOK)
	c.Writer.Flush()
}
