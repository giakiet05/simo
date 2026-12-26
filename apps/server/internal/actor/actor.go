// Package actor carries who is acting, on which calendar, through every service call.
package actor

import (
	"time"

	"github.com/google/uuid"

	"simo-online/server/internal/calendar"
)

// Source says which interface triggered a change.
type Source string

// Sources recorded with undo history.
const (
	App Source = "app"
	AI  Source = "ai"
)

// Actor is the authenticated user of a request. It never comes from request bodies
// or from model output.
type Actor struct {
	UserID   uuid.UUID
	Location *time.Location
	Currency string
	Language string
	Source   Source
	Now      time.Time
}

// Today returns the current day on the user's calendar.
func (a Actor) Today() calendar.Date {
	location := a.Location
	if location == nil {
		location = time.UTC
	}
	return calendar.DateOf(a.Now.In(location))
}

// AsAI returns the same user acting through the assistant.
func (a Actor) AsAI() Actor {
	a.Source = AI
	return a
}

// ID returns the user id for logs.
func (a Actor) ID() string { return a.UserID.String() }
