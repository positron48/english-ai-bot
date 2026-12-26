package googleauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"
)

const (
	clientID = "web.apps.googleusercontent.com"
	nonce    = "one-time-browser-nonce"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func fixtureKey(t *testing.T, id string) (*rsa.PrivateKey, []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
		Key: &key.PublicKey, KeyID: id, Use: "sig", Algorithm: "RS256",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return key, body
}

func sign(t *testing.T, key *rsa.PrivateKey, id string, alg jwt.SigningMethod, changes jwt.MapClaims) string {
	t.Helper()
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": "https://accounts.google.com", "aud": clientID, "nonce": nonce,
		"sub": "104005", "email": "learner@example.org", "email_verified": true,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	for name, value := range changes {
		if value == nil {
			delete(claims, name)
		} else {
			claims[name] = value
		}
	}
	token := jwt.NewWithClaims(alg, claims)
	token.Header["kid"] = id
	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func keyResponse(body []byte) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(bytes.NewReader(body)),
	}
}

func TestGoogleSignInAndKeyRotation(t *testing.T) {
	first, firstBody := fixtureKey(t, "a")
	second, secondBody := fixtureKey(t, "b")
	var calls atomic.Int32
	v := newVerifier(clientID, roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.URL.String() != "https://www.googleapis.com/oauth2/v3/certs" ||
			req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Body != nil {
			t.Error("unexpected public key request")
		}
		if deadline, ok := req.Context().Deadline(); !ok || time.Until(deadline) > 5*time.Second {
			t.Error("missing or excessive network timeout")
		}
		if calls.Add(1) == 1 {
			return keyResponse(firstBody), nil
		}
		return keyResponse(secondBody), nil
	}))
	for _, raw := range []string{
		sign(t, first, "a", jwt.SigningMethodRS256, nil),
		sign(t, first, "a", jwt.SigningMethodRS256, jwt.MapClaims{"iss": "accounts.google.com", "azp": clientID}),
		sign(t, second, "b", jwt.SigningMethodRS256, nil),
	} {
		got, err := v.Verify(t.Context(), raw, nonce)
		if err != nil || got != (Identity{"104005", "learner@example.org"}) {
			t.Fatalf("unexpected identity: %+v, %v", got, err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("want two JWKS fetches, got %d", calls.Load())
	}
}

func TestGoogleRejectsInvalidCredentials(t *testing.T) {
	key, body := fixtureKey(t, "a")
	untrusted, _ := fixtureKey(t, "other")
	v := newVerifier(clientID, roundTrip(func(*http.Request) (*http.Response, error) { return keyResponse(body), nil }))
	check := func(t *testing.T, verifier *Verifier, ctx context.Context, raw, expectedNonce string) {
		t.Helper()
		got, err := verifier.Verify(ctx, raw, expectedNonce)
		if got != (Identity{}) || err != errInvalid {
			t.Fatal("expected a safe error and no identity")
		}
	}
	for name, changes := range map[string]jwt.MapClaims{
		"issuer":                   {"iss": "https://accounts.example.org"},
		"audience":                 {"aud": "other"},
		"unknown co-audience":      {"aud": []string{clientID, "other"}},
		"authorized party":         {"azp": "other"},
		"empty authorized party":   {"azp": ""},
		"invalid authorized party": {"azp": 123},
		"expired":                  {"exp": time.Now().Add(-time.Minute).Unix()},
		"no expiry":                {"exp": nil},
		"not yet valid":            {"nbf": time.Now().Add(time.Hour).Unix()},
		"no issue time":            {"iat": nil},
		"future issue time":        {"iat": time.Now().Add(10 * time.Minute).Unix()},
		"missing nonce":            {"nonce": nil},
		"other nonce":              {"nonce": "another"},
		"missing subject":          {"sub": nil},
		"invalid subject":          {"sub": " "},
		"oversize subject":         {"sub": strings.Repeat("a", 256)},
		"missing email":            {"email": nil},
		"malformed email":          {"email": "learner"},
		"display name":             {"email": "Learner <learner@example.org>"},
		"unverified":               {"email_verified": false},
		"missing verification":     {"email_verified": nil},
		"wrong verification type":  {"email_verified": "false"},
	} {
		t.Run(name, func(t *testing.T) {
			check(t, v, t.Context(), sign(t, key, "a", jwt.SigningMethodRS256, changes), nonce)
		})
	}
	valid := sign(t, key, "a", jwt.SigningMethodRS256, nil)
	check(t, v, t.Context(), sign(t, untrusted, "a", jwt.SigningMethodRS256, nil), nonce)
	check(t, v, t.Context(), sign(t, key, "a", jwt.SigningMethodRS512, nil), nonce)
	check(t, v, t.Context(), "malformed", nonce)
	check(t, v, t.Context(), valid, "")
	check(t, New("   "), t.Context(), valid, nonce)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	check(t, v, cancelled, valid, nonce)
}

func TestGoogleKeysCannotRedirect(t *testing.T) {
	key, _ := fixtureKey(t, "a")
	var calls atomic.Int32
	v := newVerifier(clientID, roundTrip(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": {"https://other.example/keys"}},
			Body:       http.NoBody,
		}, nil
	}))
	raw := sign(t, key, "a", jwt.SigningMethodRS256, nil)
	if _, err := v.Verify(t.Context(), raw, nonce); err != errInvalid || calls.Load() != 1 {
		t.Fatal("expected a rejected redirect with one JWKS request")
	}
}
