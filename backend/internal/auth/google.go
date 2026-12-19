package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// CallbackPath must match the redirect URI registered in Google Cloud.
const CallbackPath = "/api/auth/google/callback"

// googleOIDC is hard-coded so the server can start while Google is unreachable.
// Source: https://accounts.google.com/.well-known/openid-configuration
var googleOIDC = oidc.ProviderConfig{ //nolint:gosec // Endpoints, not credentials.
	IssuerURL:  "https://accounts.google.com",
	AuthURL:    "https://accounts.google.com/o/oauth2/v2/auth",
	TokenURL:   "https://oauth2.googleapis.com/token",
	JWKSURL:    "https://www.googleapis.com/oauth2/v3/certs",
	Algorithms: []string{oidc.RS256},
}

// Identity is what Google vouches for about the person signing in.
type Identity struct {
	GoogleID string
	Email    string
	Name     string
}

// Google runs the OpenID Connect authorization code flow.
type Google struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	client   *http.Client
}

func NewGoogle(clientID, clientSecret, baseURL string) *Google {
	return newGoogle(googleOIDC, clientID, clientSecret, baseURL)
}

func newGoogle(cfg oidc.ProviderConfig, clientID, clientSecret, baseURL string) *Google {
	client := &http.Client{Timeout: 10 * time.Second}
	provider := cfg.NewProvider(oidc.ClientContext(context.Background(), client))
	endpoint := provider.Endpoint()
	// Without this, the library guesses and may send the one-time code twice.
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &Google{
		oauth: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Endpoint:     endpoint,
			RedirectURL:  baseURL + CallbackPath,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
		client:   client,
	}
}

func (g *Google) authURL(f flow) string {
	return g.oauth.AuthCodeURL(f.state,
		oidc.Nonce(f.nonce),
		oauth2.S256ChallengeOption(f.verifier),
		// Lets a person pick another account after being refused.
		oauth2.SetAuthURLParam("prompt", "select_account"),
	)
}

func (g *Google) exchange(ctx context.Context, code string, f flow) (Identity, error) {
	ctx = oidc.ClientContext(ctx, g.client)
	token, err := g.oauth.Exchange(ctx, code, oauth2.VerifierOption(f.verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange code: %w", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("token response has no id_token")
	}
	idToken, err := g.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return Identity{}, fmt.Errorf("verify id token: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(f.nonce)) != 1 {
		return Identity{}, errors.New("id token nonce does not match")
	}

	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("read id token claims: %w", err)
	}
	// The allow list relies on the email, so an unverified one proves nothing.
	if claims.Email == "" || !claims.EmailVerified {
		return Identity{}, errors.New("google account has no verified email")
	}
	if claims.Name == "" {
		claims.Name = claims.Email
	}
	return Identity{GoogleID: idToken.Subject, Email: claims.Email, Name: claims.Name}, nil
}
