package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSignInLimitCountsRealClients sends every request from the same proxy, as in the
// cluster. A stranger who uses up the sign-in limit must not lock anybody else out.
func TestSignInLimitCountsRealClients(t *testing.T) {
	h := start(t)
	anonymous := client{harness: h}
	signIn := func(address string) int {
		request := anonymous.request("POST", "/auth/google", object{"id_token": "not a token", "platform": "mobile"})
		request.Header.Set(clientIPHeader, address)
		return anonymous.serve(request).Status
	}
	for range signInsPerMinute {
		assert.NotEqual(t, http.StatusTooManyRequests, signIn("203.0.113.1"))
	}
	assert.Equal(t, http.StatusTooManyRequests, signIn("203.0.113.1"))
	assert.NotEqual(t, http.StatusTooManyRequests, signIn("203.0.113.2"))
}
