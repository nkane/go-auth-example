// Package auth configures the OAuth providers and the session cookie.
package auth

import (
	"net/http"

	"github.com/gorilla/sessions"
	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"
	"github.com/markbates/goth/providers/github"

	"github.com/nkane/go-auth-example/internal/config"
)

const (
	// SessionName is the cookie that holds the logged-in user's ID.
	SessionName = "session"
	// SessionMaxAge is how long a login lasts, in seconds.
	SessionMaxAge = 30 * 24 * 60 * 60
	// oauthMaxAge bounds the cookie goth uses to carry OAuth state between
	// the redirect to the provider and the callback.
	oauthMaxAge = 10 * 60
)

// Setup registers the GitHub provider with goth and returns the store for the
// app's own session cookie.
func Setup(cfg config.Config) sessions.Store {
	gothic.Store = NewStore(cfg.SessionSecret, cfg.Secure(), oauthMaxAge)
	goth.UseProviders(
		github.New(cfg.GitHubClientID, cfg.GitHubClientSecret, cfg.BaseURL+"/auth/github/callback", "read:user", "user:email"),
	)
	return NewStore(cfg.SessionSecret, cfg.Secure(), SessionMaxAge)
}

// NewStore returns a signed cookie store. Cookies are HttpOnly and
// SameSite=Lax, and Secure when the app is served over HTTPS.
func NewStore(secret []byte, secure bool, maxAge int) *sessions.CookieStore {
	s := sessions.NewCookieStore(secret)
	s.MaxAge(maxAge)
	s.Options.Path = "/"
	s.Options.HttpOnly = true
	s.Options.Secure = secure
	s.Options.SameSite = http.SameSiteLaxMode
	return s
}
