package account

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func encode(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(data)
}

func TestGoogleVerifier(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "k1", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer server.Close()
	verifier := NewGoogleVerifier([]string{"simo"})
	verifier.keysURL = server.URL

	sign := func(alg, kid string, change func(map[string]any)) string {
		claims := map[string]any{
			"iss": "https://accounts.google.com", "aud": "simo", "sub": "1", "email": "a@example.test",
			"email_verified": true, "exp": time.Now().Add(time.Hour).Unix(),
		}
		change(claims)
		body := encode(t, map[string]string{"alg": alg, "kid": kid}) + "." + encode(t, claims)
		digest := sha256.Sum256([]byte(body))
		signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		require.NoError(t, err)
		return body + "." + base64.RawURLEncoding.EncodeToString(signature)
	}
	keep := func(map[string]any) {}
	identity, err := verifier.Verify(context.Background(), sign("RS256", "k1", keep))
	require.NoError(t, err)
	assert.Equal(t, "1", identity.Subject)

	valid := sign("RS256", "k1", keep)
	for name, token := range map[string]string{
		"other app":        sign("RS256", "k1", func(c map[string]any) { c["aud"] = "other" }),
		"other issuer":     sign("RS256", "k1", func(c map[string]any) { c["iss"] = "evil" }),
		"expired":          sign("RS256", "k1", func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }),
		"unverified email": sign("RS256", "k1", func(c map[string]any) { c["email_verified"] = false }),
		"unknown key":      sign("RS256", "k2", keep),
		"no algorithm":     sign("none", "k1", keep),
		"broken signature": valid[:len(valid)-8] + "AAAAAAAA",
		"dev token":        "dev:a@example.test",
		"empty":            "",
	} {
		_, err := verifier.Verify(context.Background(), token)
		assert.ErrorIs(t, err, errBadToken, name)
	}
}
