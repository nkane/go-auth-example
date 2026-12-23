// Package server holds the HTTP routes.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/sessions"
	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"

	"github.com/nkane/go-auth-example/internal/auth"
	"github.com/nkane/go-auth-example/internal/store"
)

type Server struct {
	users     store.Users
	sessions  sessions.Store
	clientURL string
	log       *slog.Logger
}

func New(users store.Users, sessions sessions.Store, clientURL string, log *slog.Logger) *Server {
	return &Server{users: users, sessions: sessions, clientURL: clientURL, log: log}
}

func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)

	r.Get("/health", s.health)
	r.Get("/auth/{provider}", s.beginAuth)
	r.Get("/auth/{provider}/callback", s.authCallback)
	r.Post("/logout", s.logout)
	r.Get("/api/me", s.me)
	return r
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if err := s.users.Ping(ctx); err != nil {
		s.log.Error("health check failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// withProvider puts the {provider} path segment where gothic looks for it and
// reports whether that provider is registered.
func withProvider(r *http.Request) (*http.Request, bool) {
	name := chi.URLParam(r, "provider")
	if _, err := goth.GetProvider(name); err != nil {
		return r, false
	}
	q := r.URL.Query()
	q.Set("provider", name)
	r.URL.RawQuery = q.Encode()
	return r, true
}

func (s *Server) beginAuth(w http.ResponseWriter, r *http.Request) {
	r, ok := withProvider(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	gothic.BeginAuthHandler(w, r)
}

func (s *Server) authCallback(w http.ResponseWriter, r *http.Request) {
	r, ok := withProvider(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	gu, err := gothic.CompleteUserAuth(w, r)
	if err != nil {
		s.log.Warn("oauth callback failed", "provider", chi.URLParam(r, "provider"), "err", err)
		http.Redirect(w, r, s.clientURL+"/?error=login_failed", http.StatusFound)
		return
	}
	// Only the profile is kept. The provider's access token is not logged or
	// stored, because this app never calls the provider's API after login.
	u, err := s.users.Upsert(r.Context(), store.User{
		Provider:       gu.Provider,
		ProviderUserID: gu.UserID,
		Login:          gu.NickName,
		Name:           gu.Name,
		Email:          gu.Email,
		AvatarURL:      gu.AvatarURL,
	})
	if err != nil {
		s.log.Error("save user", "err", err)
		http.Redirect(w, r, s.clientURL+"/?error=login_failed", http.StatusFound)
		return
	}
	// The OAuth state cookie has done its job.
	_ = gothic.Logout(w, r)

	sess, _ := s.sessions.New(r, auth.SessionName)
	sess.Values["user_id"] = u.ID
	if err := sess.Save(r, w); err != nil {
		s.log.Error("save session", "err", err)
		http.Error(w, "could not start session", http.StatusInternalServerError)
		return
	}
	s.log.Info("login", "user_id", u.ID, "provider", u.Provider, "login", u.Login)
	http.Redirect(w, r, s.clientURL+"/", http.StatusFound)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess, err := s.sessions.Get(r, auth.SessionName)
	id, ok := sess.Values["user_id"].(int64)
	if err != nil || !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
		return
	}
	u, err := s.users.Get(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
		return
	}
	if err != nil {
		s.log.Error("load user", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// logout is POST-only. With SameSite=Lax cookies, another site can't log a
// user out by embedding a link or image.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	sess, _ := s.sessions.Get(r, auth.SessionName)
	sess.Values = map[any]any{}
	sess.Options.MaxAge = -1
	if err := sess.Save(r, w); err != nil {
		s.log.Error("clear session", "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
