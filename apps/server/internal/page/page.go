// Package page encodes list positions as opaque cursors.
package page

import (
	"encoding/base64"
	"encoding/json"
	"strconv"

	"github.com/gin-gonic/gin"

	"simo-online/server/internal/apperr"
	"simo-online/server/internal/httpserver"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// Request is the requested slice of a list.
type Request struct {
	Cursor string
	Limit  int
}

// Encode packs a position into a cursor.
func Encode(position any) (string, error) {
	data, err := json.Marshal(position)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

// Decode unpacks a cursor made by Encode.
func Decode(cursor string, position any) error {
	data, err := base64.RawURLEncoding.DecodeString(cursor)
	if err == nil {
		err = json.Unmarshal(data, position)
	}
	if err != nil {
		return apperr.New(apperr.Malformed, "The cursor is not valid.")
	}
	return nil
}

// Read takes cursor and limit from the query string. It writes the error response
// and returns false when limit is out of range.
func Read(c *gin.Context) (Request, bool) {
	request := Request{Cursor: c.Query("cursor"), Limit: defaultLimit}
	if text := c.Query("limit"); text != "" {
		limit, err := strconv.Atoi(text)
		if err != nil || limit < 1 || limit > maxLimit {
			httpserver.Fail(c, apperr.New(apperr.Malformed, "limit must be between 1 and 200."))
			return request, false
		}
		request.Limit = limit
	}
	return request, true
}
