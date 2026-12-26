// Package auth handles OIDC login (PocketID or any other provider) and CSRF.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/session"
	"golang.org/x/oauth2"
)

type Auth struct {
	cfg      oauth2.Config
	verifier *oidc.IDTokenVerifier
	store    *session.Store
	group    string
}

func random() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func New(ctx context.Context) (*Auth, error) {
	env := map[string]string{}
	for _, k := range []string{"OIDC_ISSUER", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "BASE_URL", "ALLOWED_GROUP"} {
		if env[k] = os.Getenv(k); env[k] == "" {
			return nil, errors.New(k + " is required")
		}
	}
	p, err := oidc.NewProvider(ctx, env["OIDC_ISSUER"])
	if err != nil {
		return nil, err
	}
	return &Auth{
		cfg: oauth2.Config{
			ClientID:     env["OIDC_CLIENT_ID"],
			ClientSecret: env["OIDC_CLIENT_SECRET"],
			Endpoint:     p.Endpoint(),
			RedirectURL:  strings.TrimRight(env["BASE_URL"], "/") + "/callback",
			Scopes:       []string{oidc.ScopeOpenID, "profile", "groups"},
		},
		verifier: p.Verifier(&oidc.Config{ClientID: env["OIDC_CLIENT_ID"]}),
		store: session.NewStore(session.Config{
			CookieSecure:    true,
			CookieHTTPOnly:  true,
			CookieSameSite:  "Lax",
			IdleTimeout:     time.Hour,
			AbsoluteTimeout: 8 * time.Hour,
		}),
		group: env["ALLOWED_GROUP"],
	}, nil
}

func (a *Auth) Login(c fiber.Ctx) error {
	s, err := a.store.Get(c)
	if err != nil {
		return err
	}
	defer s.Release()
	state, nonce, pkce := random(), random(), oauth2.GenerateVerifier()
	s.Set("state", state)
	s.Set("nonce", nonce)
	s.Set("pkce", pkce)
	if err := s.Save(); err != nil {
		return err
	}
	return c.Redirect().To(a.cfg.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(pkce)))
}

func (a *Auth) Callback(c fiber.Ctx) error {
	s, err := a.store.Get(c)
	if err != nil {
		return err
	}
	defer s.Release()
	state, _ := s.Get("state").(string)
	nonce, _ := s.Get("nonce").(string)
	pkce, _ := s.Get("pkce").(string)
	if state == "" || c.Query("state") != state {
		return fiber.NewError(fiber.StatusBadRequest, "bad state")
	}
	tok, err := a.cfg.Exchange(c.Context(), c.Query("code"), oauth2.VerifierOption(pkce))
	if err != nil {
		return fiber.ErrUnauthorized
	}
	raw, _ := tok.Extra("id_token").(string)
	id, err := a.verifier.Verify(c.Context(), raw)
	if err != nil || id.Nonce != nonce {
		return fiber.ErrUnauthorized
	}
	var claims struct {
		Groups []string `json:"groups"`
	}
	if err := id.Claims(&claims); err != nil || !slices.Contains(claims.Groups, a.group) {
		return fiber.ErrForbidden
	}
	// New session ID after login prevents session fixation.
	if err := s.Regenerate(); err != nil {
		return err
	}
	s.Delete("state")
	s.Delete("nonce")
	s.Delete("pkce")
	s.Set("user", id.Subject)
	s.Set("csrf", random())
	if err := s.Save(); err != nil {
		return err
	}
	return c.Redirect().To("/")
}

// Require protects routes. Non-GET requests also need the CSRF header.
func (a *Auth) Require(c fiber.Ctx) error {
	s, err := a.store.Get(c)
	if err != nil {
		return err
	}
	defer s.Release()
	user, _ := s.Get("user").(string)
	token, _ := s.Get("csrf").(string)
	if user == "" {
		if c.Method() != fiber.MethodGet {
			return fiber.ErrUnauthorized
		}
		return c.Redirect().To("/login")
	}
	if c.Method() != fiber.MethodGet && subtle.ConstantTimeCompare([]byte(c.Get("X-CSRF-Token")), []byte(token)) != 1 {
		return fiber.ErrForbidden
	}
	c.Locals("csrf", token)
	return c.Next()
}
