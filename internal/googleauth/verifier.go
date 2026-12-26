// Package googleauth checks Google Identity Services credentials for one web client.
package googleauth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	issuer  = "https://accounts.google.com"
	jwksURL = "https://www.googleapis.com/oauth2/v3/certs"
)

// Keep ID tokens, their claims and upstream responses out of callers' logs.
var errInvalid = errors.New("invalid Google credential")

// Identity is keyed by Google's stable subject. Email may change and is for display.
type Identity struct {
	Subject, Email string
}

type Verifier struct {
	clientID string
	tokens   *oidc.IDTokenVerifier
}

// New creates a reusable verifier. Its remote key set fetches public keys lazily
// and shares them across sign-ins, including concurrent requests.
func New(clientID string) *Verifier {
	return newVerifier(clientID, http.DefaultTransport)
}

func newVerifier(clientID string, transport http.RoundTripper) *Verifier {
	clientID = strings.TrimSpace(clientID)
	client := &http.Client{
		Transport:     transport,
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	ctx := oidc.ClientContext(context.Background(), client)
	keys := oidc.NewRemoteKeySet(ctx, jwksURL)
	return &Verifier{clientID, oidc.NewVerifier(issuer, keys, &oidc.Config{
		ClientID:             clientID,
		SupportedSigningAlgs: []string{oidc.RS256},
	})}
}

// Verify checks the credential against the nonce issued for this browser.
// The caller owns CSRF checks and must consume the challenge only once.
func (v *Verifier) Verify(ctx context.Context, credential, nonce string) (Identity, error) {
	if v == nil || v.clientID == "" || credential == "" || strings.TrimSpace(nonce) == "" || ctx.Err() != nil {
		return Identity{}, errInvalid
	}
	// go-oidc verifies signature, both permitted Google issuer forms, audience
	// membership and expiry. This app trusts exactly one audience.
	token, err := v.tokens.Verify(ctx, credential)
	if err != nil || len(token.Audience) != 1 || subtle.ConstantTimeCompare([]byte(token.Nonce), []byte(nonce)) != 1 {
		return Identity{}, errInvalid
	}
	if token.IssuedAt.IsZero() || token.IssuedAt.After(time.Now().Add(5*time.Minute)) || !token.IssuedAt.Before(token.Expiry) {
		return Identity{}, errInvalid
	}
	if len(token.Subject) == 0 || len(token.Subject) > 255 || strings.IndexFunc(token.Subject, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return Identity{}, errInvalid
	}
	var claims struct {
		AuthorizedParty json.RawMessage `json:"azp"`
		Email           string          `json:"email"`
		EmailVerified   bool            `json:"email_verified"`
	}
	if err := token.Claims(&claims); err != nil || !claims.EmailVerified {
		return Identity{}, errInvalid
	}
	if claims.AuthorizedParty != nil {
		var presenter string
		if err := json.Unmarshal(claims.AuthorizedParty, &presenter); err != nil || presenter != v.clientID {
			return Identity{}, errInvalid
		}
	}
	address, err := mail.ParseAddress(claims.Email)
	if err != nil || address.Address != claims.Email {
		return Identity{}, errInvalid
	}
	return Identity{Subject: token.Subject, Email: claims.Email}, nil
}
