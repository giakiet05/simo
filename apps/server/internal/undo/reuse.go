package undo

import (
	"github.com/google/uuid"

	"simo-online/server/internal/apperr"
)

// NewID returns the id chosen by the client, or a fresh time-ordered one.
func NewID(chosen *uuid.UUID) uuid.UUID {
	if chosen != nil {
		return *chosen
	}
	return uuid.Must(uuid.NewV7())
}

// Reuse makes creation safe to retry. It takes the result of looking up the new
// record's id and reports whether the record still has to be created.
//
// same says whether the existing record holds the content being created. When it does
// not, the id belongs to something else and ID_CONFLICT is returned.
func Reuse[T any](existing T, err error, same bool) (item T, isNew bool, _ error) {
	switch {
	case apperr.Is(err, apperr.NotFound):
		return item, true, nil
	case err != nil:
		return item, false, err
	case !same:
		return item, false, apperr.New(apperr.IDConflict, "This id is already in use.")
	}
	return existing, false, nil
}
