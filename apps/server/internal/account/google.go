package account

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	googleKeysURL = "https://www.googleapis.com/oauth2/v3/certs"
	keyLifetime   = time.Hour
	clockSkew     = time.Minute
)

var errBadToken = errors.New("identity token rejected")

// Identity is a verified external account.
type Identity struct {
	Subject   string
	Email     string
	Name      string
	AvatarURL string
}

// Verifier proves that an identity token belongs to a person.
type Verifier interface {
	Verify(ctx context.Context, token string) (Identity, error)
}

// GoogleVerifier checks Google ID tokens against Google's published keys.
type GoogleVerifier struct {
	audiences []string
	keysURL   string
	client    *http.Client
	now       func() time.Time

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
}

// NewGoogleVerifier accepts tokens issued for one of the given OAuth client ids.
func NewGoogleVerifier(audiences []string) *GoogleVerifier {
	return &GoogleVerifier{
		audiences: audiences, keysURL: googleKeysURL,
		client: &http.Client{Timeout: 8 * time.Second}, now: time.Now,
	}
}

// Verify checks the signature, issuer, audience, expiry and verified email.
func (v *GoogleVerifier) Verify(ctx context.Context, token string) (Identity, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, errBadToken
	}
	var header struct {
		Algorithm string `json:"alg"`
		KeyID     string `json:"kid"`
	}
	var claims struct {
		Issuer        string `json:"iss"`
		Audience      string `json:"aud"`
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
		ExpiresAt     int64  `json:"exp"`
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || decodePart(parts[0], &header) != nil || decodePart(parts[1], &claims) != nil || header.Algorithm != "RS256" {
		return Identity{}, errBadToken
	}
	key, err := v.key(ctx, header.KeyID)
	if err != nil {
		return Identity{}, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) != nil {
		return Identity{}, errBadToken
	}
	validIssuer := claims.Issuer == "accounts.google.com" || claims.Issuer == "https://accounts.google.com"
	expired := v.now().Add(-clockSkew).After(time.Unix(claims.ExpiresAt, 0))
	if !validIssuer || expired || !slices.Contains(v.audiences, claims.Audience) || claims.Subject == "" || !claims.EmailVerified {
		return Identity{}, errBadToken
	}
	return Identity{Subject: claims.Subject, Email: claims.Email, Name: claims.Name, AvatarURL: claims.Picture}, nil
}

func decodePart(part string, target any) error {
	data, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return fmt.Errorf("decode token part: %w", err)
	}
	return json.Unmarshal(data, target)
}

// key returns a signing key, refreshing the set when it is old or the key is unknown.
func (v *GoogleVerifier) key(ctx context.Context, id string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	age := v.now().Sub(v.fetched)
	key, known := v.keys[id]
	// Unknown ids trigger at most one refresh per minute, so junk tokens cannot flood Google.
	if (known && age < keyLifetime) || (!known && v.keys != nil && age < time.Minute) {
		if !known {
			return nil, errBadToken
		}
		return key, nil
	}
	keys, err := v.fetch(ctx)
	if err != nil {
		if known {
			return key, nil
		}
		return nil, err
	}
	v.keys, v.fetched = keys, v.now()
	if key = keys[id]; key == nil {
		return nil, errBadToken
	}
	return key, nil
}

func (v *GoogleVerifier) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.keysURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build key request: %w", err)
	}
	response, err := v.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch google keys: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch google keys: status %d", response.StatusCode)
	}
	var document struct {
		Keys []struct {
			ID       string `json:"kid"`
			Modulus  string `json:"n"`
			Exponent string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, response.Body, 1<<20)).Decode(&document); err != nil {
		return nil, fmt.Errorf("decode google keys: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey, len(document.Keys))
	for _, item := range document.Keys {
		modulus, modulusErr := base64.RawURLEncoding.DecodeString(item.Modulus)
		exponent, exponentErr := base64.RawURLEncoding.DecodeString(item.Exponent)
		if modulusErr != nil || exponentErr != nil {
			continue
		}
		keys[item.ID] = &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: int(new(big.Int).SetBytes(exponent).Int64())}
	}
	return keys, nil
}

// DevVerifier accepts "dev:<email>" without any proof. Configuration refuses to
// enable it in production.
type DevVerifier struct{ Next Verifier }

// Verify accepts development tokens and passes the rest to the real verifier.
func (v DevVerifier) Verify(ctx context.Context, token string) (Identity, error) {
	email, isDev := strings.CutPrefix(token, "dev:")
	if !isDev {
		return v.Next.Verify(ctx, token)
	}
	name, _, valid := strings.Cut(email, "@")
	if !valid || name == "" {
		return Identity{}, errBadToken
	}
	return Identity{Subject: "dev:" + email, Email: email, Name: name}, nil
}
