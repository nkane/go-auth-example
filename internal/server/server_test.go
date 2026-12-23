package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"
	"golang.org/x/oauth2"

	"github.com/nkane/go-auth-example/internal/auth"
	"github.com/nkane/go-auth-example/internal/store"
)

// fakeProvider is an OAuth provider that skips the network: BeginAuth points
// at a URL carrying the state, and Authorize accepts the code "good-code".
type fakeProvider struct{}

type fakeSession struct {
	AuthURL string
	Token   string
}

func (fakeProvider) Name() string                { return "fake" }
func (fakeProvider) SetName(string)              {}
func (fakeProvider) Debug(bool)                  {}
func (fakeProvider) RefreshTokenAvailable() bool { return false }
func (fakeProvider) RefreshToken(string) (*oauth2.Token, error) {
	return nil, errors.New("not supported")
}
func (fakeProvider) BeginAuth(state string) (goth.Session, error) {
	return &fakeSession{AuthURL: "https://fake.example/authorize?state=" + url.QueryEscape(state)}, nil
}
func (fakeProvider) UnmarshalSession(data string) (goth.Session, error) {
	s := &fakeSession{}
	return s, json.Unmarshal([]byte(data), s)
}
func (fakeProvider) FetchUser(s goth.Session) (goth.User, error) {
	if s.(*fakeSession).Token == "" {
		return goth.User{}, errors.New("not authorized")
	}
	return goth.User{
		Provider: "fake", UserID: "42", NickName: "octocat", Name: "The Octocat",
		Email: "octocat@example.com", AvatarURL: "https://example.com/a.png",
	}, nil
}

func (s *fakeSession) GetAuthURL() (string, error) { return s.AuthURL, nil }
func (s *fakeSession) Marshal() string {
	b, _ := json.Marshal(s)
	return string(b)
}
func (s *fakeSession) Authorize(_ goth.Provider, params goth.Params) (string, error) {
	if params.Get("code") != "good-code" {
		return "", errors.New("bad code")
	}
	s.Token = "token"
	return s.Token, nil
}

// memUsers is an in-memory store.Users.
type memUsers struct {
	mu     sync.Mutex
	byID   map[int64]store.User
	down   bool
	nextID int64
}

func newMemUsers() *memUsers { return &memUsers{byID: map[int64]store.User{}} }

func (m *memUsers) Upsert(_ context.Context, u store.User) (store.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for id, existing := range m.byID {
		if existing.Provider == u.Provider && existing.ProviderUserID == u.ProviderUserID {
			u.ID, u.CreatedAt, u.LastLoginAt = id, existing.CreatedAt, now
			m.byID[id] = u
			return u, nil
		}
	}
	m.nextID++
	u.ID, u.CreatedAt, u.LastLoginAt = m.nextID, now, now
	m.byID[u.ID] = u
	return u, nil
}

func (m *memUsers) Get(_ context.Context, id int64) (store.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byID[id]
	if !ok {
		return store.User{}, store.ErrNotFound
	}
	return u, nil
}

func (m *memUsers) Ping(context.Context) error {
	if m.down {
		return errors.New("database down")
	}
	return nil
}

const clientURL = "http://client.test"

var secret = []byte("0123456789abcdef0123456789abcdef")

func newTestServer(t *testing.T) (*httptest.Server, *http.Client, *memUsers) {
	t.Helper()
	goth.UseProviders(fakeProvider{})
	gothic.Store = auth.NewStore(secret, false, 600)
	users := newMemUsers()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ts := httptest.NewServer(New(users, auth.NewStore(secret, false, auth.SessionMaxAge), clientURL, log).Routes())
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		// Stop at redirects so each hop can be checked.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return ts, client, users
}

func get(t *testing.T, c *http.Client, u string) *http.Response {
	t.Helper()
	resp, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// beginLogin starts the flow and returns the state the provider was sent.
func beginLogin(t *testing.T, ts *httptest.Server, c *http.Client) string {
	t.Helper()
	resp := get(t, c, ts.URL+"/auth/fake")
	if resp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("begin: status %d, want 307", resp.StatusCode)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	if loc.Host != "fake.example" {
		t.Fatalf("begin: redirected to %s, want the provider", loc)
	}
	state := loc.Query().Get("state")
	if state == "" {
		t.Fatal("begin: no state in provider URL")
	}
	return state
}

func TestLoginFlow(t *testing.T) {
	ts, c, users := newTestServer(t)

	if resp := get(t, c, ts.URL+"/api/me"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me before login: status %d, want 401", resp.StatusCode)
	}

	state := beginLogin(t, ts, c)
	resp := get(t, c, ts.URL+"/auth/fake/callback?code=good-code&state="+url.QueryEscape(state))
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != clientURL+"/" {
		t.Fatalf("callback: status %d to %q, want 302 to client", resp.StatusCode, resp.Header.Get("Location"))
	}
	var sessionCookie *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == auth.SessionName {
			sessionCookie = ck
		}
	}
	if sessionCookie == nil || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("callback: session cookie %+v, want HttpOnly SameSite=Lax", sessionCookie)
	}

	resp = get(t, c, ts.URL+"/api/me")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me after login: status %d, want 200", resp.StatusCode)
	}
	var me store.User
	if err := json.NewDecoder(resp.Body).Decode(&me); err != nil {
		t.Fatal(err)
	}
	if me.Login != "octocat" || me.Provider != "fake" || me.ProviderUserID != "42" {
		t.Fatalf("me: got %+v", me)
	}
	if len(users.byID) != 1 {
		t.Fatalf("users stored: %d, want 1", len(users.byID))
	}

	// Logging in again updates the same user instead of creating another.
	state = beginLogin(t, ts, c)
	get(t, c, ts.URL+"/auth/fake/callback?code=good-code&state="+url.QueryEscape(state))
	if len(users.byID) != 1 {
		t.Fatalf("users after second login: %d, want 1", len(users.byID))
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/logout", nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: status %d, want 204", resp.StatusCode)
	}
	if resp := get(t, c, ts.URL+"/api/me"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me after logout: status %d, want 401", resp.StatusCode)
	}
}

func TestCallbackRejectsBadState(t *testing.T) {
	ts, c, users := newTestServer(t)
	beginLogin(t, ts, c)
	resp := get(t, c, ts.URL+"/auth/fake/callback?code=good-code&state=forged")
	if !strings.Contains(resp.Header.Get("Location"), "error=login_failed") {
		t.Fatalf("forged state: redirected to %q, want login_failed", resp.Header.Get("Location"))
	}
	if len(users.byID) != 0 {
		t.Fatal("forged state created a user")
	}
}

func TestCallbackRejectsBadCode(t *testing.T) {
	ts, c, users := newTestServer(t)
	state := beginLogin(t, ts, c)
	resp := get(t, c, ts.URL+"/auth/fake/callback?code=wrong&state="+url.QueryEscape(state))
	if !strings.Contains(resp.Header.Get("Location"), "error=login_failed") {
		t.Fatalf("bad code: redirected to %q, want login_failed", resp.Header.Get("Location"))
	}
	if len(users.byID) != 0 {
		t.Fatal("bad code created a user")
	}
}

func TestCallbackWithoutBeginFails(t *testing.T) {
	ts, c, _ := newTestServer(t)
	resp := get(t, c, ts.URL+"/auth/fake/callback?code=good-code&state=x")
	if !strings.Contains(resp.Header.Get("Location"), "error=login_failed") {
		t.Fatalf("no begin: redirected to %q, want login_failed", resp.Header.Get("Location"))
	}
}

func TestUnknownProvider(t *testing.T) {
	ts, c, _ := newTestServer(t)
	for _, p := range []string{"/auth/nope", "/auth/nope/callback"} {
		if resp := get(t, c, ts.URL+p); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, resp.StatusCode)
		}
	}
}

func TestTamperedSessionIsRejected(t *testing.T) {
	ts, c, _ := newTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/me", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionName, Value: "forged-value"})
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tampered cookie: status %d, want 401", resp.StatusCode)
	}
}

func TestLogoutRequiresPost(t *testing.T) {
	ts, c, _ := newTestServer(t)
	if resp := get(t, c, ts.URL+"/logout"); resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /logout: status %d, want 405", resp.StatusCode)
	}
}

func TestHealth(t *testing.T) {
	ts, c, users := newTestServer(t)
	if resp := get(t, c, ts.URL+"/health"); resp.StatusCode != http.StatusOK {
		t.Fatalf("health: status %d, want 200", resp.StatusCode)
	}
	users.down = true
	if resp := get(t, c, ts.URL+"/health"); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("health with db down: status %d, want 503", resp.StatusCode)
	}
}
